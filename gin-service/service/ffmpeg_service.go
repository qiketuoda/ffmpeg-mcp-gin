package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"ffmpeg-mcp/gin-service/dto"
	apperr "ffmpeg-mcp/gin-service/pkg/errors"
	"ffmpeg-mcp/gin-service/pkg/executor"
	"ffmpeg-mcp/gin-service/pkg/ffmpeg"
	"ffmpeg-mcp/gin-service/pkg/idgen"
	"ffmpeg-mcp/gin-service/pkg/storage"
	"ffmpeg-mcp/gin-service/pkg/store"
)

// FFmpegService 全场景能力契约。每个方法产出异步任务或直接返回探测结果。
type FFmpegService interface {
	Probe(ctx context.Context, path string) (map[string]interface{}, error)
	Transcode(ctx context.Context, req *dto.TranscodeRequest) (*dto.SubmitResponse, error)
	Cut(ctx context.Context, req *dto.CutRequest) (*dto.SubmitResponse, error)
	Concat(ctx context.Context, req *dto.ConcatRequest) (*dto.SubmitResponse, error)
	Thumbnail(ctx context.Context, req *dto.ThumbnailRequest) (*dto.SubmitResponse, error)
	Scale(ctx context.Context, req *dto.ScaleRequest) (*dto.SubmitResponse, error)
	Overlay(ctx context.Context, req *dto.OverlayRequest) (*dto.SubmitResponse, error)
	Subtitle(ctx context.Context, req *dto.SubtitleRequest) (*dto.SubmitResponse, error)
	Audio(ctx context.Context, req *dto.AudioRequest) (*dto.SubmitResponse, error)
	GIF(ctx context.Context, req *dto.GIFRequest) (*dto.SubmitResponse, error)
	Filter(ctx context.Context, req *dto.FilterRequest) (*dto.SubmitResponse, error)
	QualityCheck(ctx context.Context, req *dto.QualityCheckRequest) (*ffmpeg.QualityReport, error)
	GetTask(id string) (*store.Task, error)
	ListTasks(limit, offset int) ([]*store.Task, error)
	CancelTask(id string) error
	SetExecutor(e executor.Executor)
	// ExecuteJob 供独立 Worker 调用：重建依赖后执行投递过来的 job。
	ExecuteJob(ctx context.Context, job executor.Job) error
}

type ffmpegServiceImpl struct {
	*BaseService
	engine      *ffmpeg.Engine
	storage     storage.ObjectStore           // 产物存储适配层（local/cos/oss）
	signTTL     int                           // 预签名有效期
	cancel      map[string]context.CancelFunc // 运行任务取消句柄（本实例）
	coordinator store.Coordinator             // Redis 协同层（进度/锁/跨实例取消）， sqlite 下为 Noop
	executor    executor.Executor             // 任务执行器（local 进程内 / queue 外部 Worker）
}

// NewFFmpegService 构造函数注入：BaseService(DAO) + Engine + Storage + Coordinator(可选) + Executor(可选)。
// 可选参数兼容旧调用；未传时用 NoopCoordinator + LocalExecutor（进程内语义）。
func NewFFmpegService(s store.TaskStore, eng *ffmpeg.Engine, objStore storage.ObjectStore, signTTL int, coord ...store.Coordinator) FFmpegService {
	svc := &ffmpegServiceImpl{
		BaseService: NewBaseTaskService(s),
		engine:      eng,
		storage:     objStore,
		signTTL:     signTTL,
		cancel:      make(map[string]context.CancelFunc),
		coordinator: store.NoopCoordinator{},
		executor:    executor.LocalExecutor{},
	}
	if len(coord) > 0 && coord[0] != nil {
		svc.coordinator = coord[0]
	}
	if svc.storage == nil {
		svc.storage, _ = storage.NewStore(storage.Config{Backend: "local"})
	}
	if svc.signTTL <= 0 {
		svc.signTTL = 3600
	}
	// 进度回调：优先写 Redis 协同层（高频、不落库），由 RedisCachedStore 负责终态回源。
	eng.SetProgressCallback(func(id string, pct int) {
		_ = svc.coordinator.SetProgress(context.Background(), id, pct)
		if t, err := svc.Get(id); err == nil {
			t.Progress = pct
			t.Status = "running"
			_ = svc.Update(t)
		}
	})
	// 审计回调：全量命令落日志
	eng.SetAuditCallback(func(cmd string, args []string, dur time.Duration, err error) {
		log.Printf("[AUDIT] cmd=%s dur=%s err=%v args=%s", cmd, dur, err, strings.Join(args, " "))
	})
	return svc
}

// SetExecutor 由组合根注入任务执行器（local / queue）。
func (s *ffmpegServiceImpl) SetExecutor(e executor.Executor) {
	if e != nil {
		s.executor = e
	}
}

// ExecuteJob 供独立 Worker（SCF 函数）收到投递后调用，复用与 local 相同的执行 handler。
func (s *ffmpegServiceImpl) ExecuteJob(ctx context.Context, job executor.Job) error {
	return s.executeJob(ctx, job)
}

// ===== 同步能力 =====

func (s *ffmpegServiceImpl) Probe(ctx context.Context, path string) (map[string]interface{}, error) {
	if strings.TrimSpace(path) == "" {
		return nil, apperr.Business("path 不能为空")
	}
	result, err := s.engine.Probe(ctx, path)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	return result, nil
}

func (s *ffmpegServiceImpl) QualityCheck(ctx context.Context, req *dto.QualityCheckRequest) (*ffmpeg.QualityReport, error) {
	if strings.TrimSpace(req.Input) == "" {
		return nil, apperr.Business("input 不能为空")
	}
	report, err := s.engine.QualityCheck(ctx, req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	return report, nil
}

// ===== 异步能力：提交 → 返回 task_id =====

func (s *ffmpegServiceImpl) Transcode(ctx context.Context, req *dto.TranscodeRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	ext := firstNonEmpty(req.Format, "mp4")
	out := s.engine.OutputPath("", ext) // 占位，submit 时会用 taskID 重算
	_ = out
	args := []string{"-i", in}
	if req.VideoCodec != "" {
		args = append(args, "-c:v", req.VideoCodec)
	} else {
		args = append(args, "-c:v", "libx264")
	}
	if req.CRF > 0 {
		args = append(args, "-crf", fmt.Sprint(req.CRF))
	}
	if req.Preset != "" {
		args = append(args, "-preset", req.Preset)
	}
	if req.VideoBitrate != "" {
		args = append(args, "-b:v", req.VideoBitrate)
	}
	if req.AudioCodec != "" {
		args = append(args, "-c:a", req.AudioCodec)
	} else {
		args = append(args, "-c:a", "aac")
	}
	if req.Resolution != "" {
		args = append(args, "-vf", fmt.Sprintf("scale=%s", req.Resolution))
	}
	if req.FPS > 0 {
		args = append(args, "-r", fmt.Sprint(req.FPS))
	}
	return s.submit("transcode", in, ext, args, req)

}

func (s *ffmpegServiceImpl) Cut(ctx context.Context, req *dto.CutRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	args := []string{}
	if req.Start != "" {
		args = append(args, "-ss", req.Start)
	}
	args = append(args, "-i", in)
	if req.End != "" {
		args = append(args, "-to", req.End)
	}
	if req.Duration != "" {
		args = append(args, "-t", req.Duration)
	}
	if req.Precise {
		args = append(args, "-c:v", "libx264", "-c:a", "aac")
	} else {
		args = append(args, "-c", "copy")
	}
	return s.submit("cut", in, "mp4", args, req)
}

func (s *ffmpegServiceImpl) Concat(ctx context.Context, req *dto.ConcatRequest) (*dto.SubmitResponse, error) {
	if len(req.Inputs) == 0 {
		return nil, apperr.Business("inputs 至少 2 个")
	}
	var resolved []string
	for _, in := range req.Inputs {
		abs, err := s.engine.ResolveInput(in)
		if err != nil {
			return nil, apperr.Business("%v", err)
		}
		resolved = append(resolved, abs)
	}
	// concat demuxer 需要清单文件，写入 workDir（白名单内）
	listFile := fmt.Sprintf("%s/concat_%d.txt", s.engine.WorkDir(), time.Now().UnixNano())
	var b strings.Builder
	for _, f := range resolved {
		b.WriteString(fmt.Sprintf("file '%s'\n", strings.ReplaceAll(f, "'", "'\\''")))
	}
	if err := writeFile(listFile, []byte(b.String())); err != nil {
		return nil, err
	}
	args := []string{"-f", "concat", "-safe", "0", "-i", listFile}
	if req.Reencode {
		args = append(args, "-c:v", "libx264", "-c:a", "aac")
	} else {
		args = append(args, "-c", "copy")
	}
	ext := firstNonEmpty(req.OutputExt, "mp4")
	return s.submit("concat", resolved[0], ext, args, req)
}

func (s *ffmpegServiceImpl) Thumbnail(ctx context.Context, req *dto.ThumbnailRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	args := []string{}
	if req.Time != "" {
		args = append(args, "-ss", req.Time)
	}
	args = append(args, "-i", in, "-frames:v", "1")
	vf := []string{}
	if req.Width > 0 {
		vf = append(vf, fmt.Sprintf("scale=%d:-2", req.Width))
	}
	if len(vf) > 0 {
		args = append(args, "-vf", strings.Join(vf, ","))
	}
	ext := firstNonEmpty(req.Format, "jpg")
	return s.submit("thumbnail", in, ext, args, req)
}

func (s *ffmpegServiceImpl) Scale(ctx context.Context, req *dto.ScaleRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	if req.Width <= 0 || req.Height <= 0 {
		return nil, apperr.Business("width 和 height 必须为正整数")
	}
	scale := fmt.Sprintf("%d:%d", req.Width, req.Height)
	switch req.Fit {
	case "contain":
		scale = fmt.Sprintf("%d:%d:force_original_aspect_ratio=decrease", req.Width, req.Height)
	case "cover":
		scale = fmt.Sprintf("%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", req.Width, req.Height, req.Width, req.Height)
	}
	args := []string{"-i", in, "-vf", fmt.Sprintf("scale=%s", scale), "-c:a", "copy"}
	return s.submit("scale", in, "mp4", args, req)
}

func (s *ffmpegServiceImpl) Overlay(ctx context.Context, req *dto.OverlayRequest) (*dto.SubmitResponse, error) {
	bg, err := s.engine.ResolveInput(req.Background)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	ov, err := s.engine.ResolveInput(req.Overlay)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	x, y := req.X, req.Y
	if x == 0 && y == 0 {
		x, y = 10, 10
	}
	fc := fmt.Sprintf("[1:v]%s[ov];[0:v][ov]overlay=%d:%d", overlayScale(req.Scale), x, y)
	args := []string{"-i", bg, "-i", ov, "-filter_complex", fc, "-c:a", "copy"}
	if req.Loop {
		args = append(args, "-shortest")
	}
	return s.submit("overlay", bg, "mp4", args, req)
}

func (s *ffmpegServiceImpl) Subtitle(ctx context.Context, req *dto.SubtitleRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	sub, err := s.engine.ResolveInput(req.Subtitle)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	// 路径中的 : 需转义供 filter 使用
	subEsc := strings.ReplaceAll(sub, ":", "\\:")
	vf := fmt.Sprintf("subtitles='%s'", subEsc)
	if req.Style != "" {
		vf = fmt.Sprintf("subtitles='%s':force_style='%s'", subEsc, req.Style)
	}
	if req.Encoding != "" {
		vf += ":charenc=" + req.Encoding
	}
	args := []string{"-i", in, "-vf", vf, "-c:a", "copy"}
	return s.submit("subtitle", in, "mp4", args, req)
}

func (s *ffmpegServiceImpl) Audio(ctx context.Context, req *dto.AudioRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	var args []string
	ext := "mp3"
	switch req.Operation {
	case "extract":
		codec := firstNonEmpty(req.Codec, "libmp3lame")
		args = []string{"-i", in, "-vn", "-c:a", codec, "-q:a", "2"}
	case "mix":
		bgm, err := s.engine.ResolveInput(req.BgMusic)
		if err != nil {
			return nil, apperr.Business("%v", err)
		}
		args = []string{"-i", in, "-i", bgm,
			"-filter_complex", "[0:a][1:a]amix=inputs=2:duration=first:dropout_transition=2[a]",
			"-map", "0:v", "-map", "[a]", "-c:v", "copy", "-shortest"}
		ext = "mp4"
	case "volume":
		args = []string{"-i", in, "-af", fmt.Sprintf("volume=%.2fdB", req.VolumeDB), "-c:v", "copy"}
		ext = "mp4"
	case "silence_remove":
		th := req.Threshold
		if th == 0 {
			th = -35
		}
		args = []string{"-i", in, "-af",
			fmt.Sprintf("silenceremove=start_periods=1:start_duration=0.1:start_threshold=%.0fdB:detection=peak", th),
			"-c:v", "copy"}
		ext = "mp4"
	case "normalize":
		lufs := req.TargetLUFS
		if lufs == 0 {
			lufs = -14
		}
		args = []string{"-i", in, "-af", fmt.Sprintf("loudnorm=I=%.0f", lufs), "-c:v", "copy"}
		ext = "mp4"
	default:
		return nil, apperr.Business("不支持的音频操作: %s", req.Operation)
	}
	return s.submit("audio_"+req.Operation, in, ext, args, req)
}

func (s *ffmpegServiceImpl) GIF(ctx context.Context, req *dto.GIFRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	args := []string{}
	if req.Start != "" {
		args = append(args, "-ss", req.Start)
	}
	args = append(args, "-i", in)
	if req.Duration != "" {
		args = append(args, "-t", req.Duration)
	}
	fps := req.FPS
	if fps == 0 {
		fps = 10
	}
	w := req.Width
	if w == 0 {
		w = 480
	}
	vf := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen[p];[s1][p]paletteuse", fps, w)
	args = append(args, "-vf", vf, "-loop", "0")
	return s.submit("gif", in, "gif", args, req)
}

func (s *ffmpegServiceImpl) Filter(ctx context.Context, req *dto.FilterRequest) (*dto.SubmitResponse, error) {
	in, err := s.engine.ResolveInput(req.Input)
	if err != nil {
		return nil, apperr.Business("%v", err)
	}
	if strings.TrimSpace(req.FilterComplex) == "" {
		return nil, apperr.Business("filter_complex 不能为空")
	}
	// 白名单滤镜校验：仅放行安全的滤镜名，阻断文件协议
	if !validateFilter(req.FilterComplex) {
		return nil, apperr.Business("filter_complex 含非法滤镜或协议")
	}
	args := []string{"-i", in, "-filter_complex", req.FilterComplex}
	ext := firstNonEmpty(req.OutputExt, "mp4")
	return s.submit("filter", in, ext, args, req)
}

// ===== 任务管理 =====

func (s *ffmpegServiceImpl) GetTask(id string) (*store.Task, error) {
	t, err := s.Get(id)
	if err != nil {
		return nil, apperr.NotFound("任务不存在: %s", id)
	}
	return t, nil
}

func (s *ffmpegServiceImpl) ListTasks(limit, offset int) ([]*store.Task, error) {
	return s.List(limit, offset)
}

func (s *ffmpegServiceImpl) CancelTask(id string) error {
	t, err := s.Get(id)
	if err != nil {
		return apperr.NotFound("任务不存在: %s", id)
	}
	if t.Status == "done" || t.Status == "failed" {
		return apperr.Business("任务已结束，无法取消")
	}
	if cancel, ok := s.cancel[id]; ok {
		cancel() // 本实例：直接取消 context
	}
	// 跨实例：发布取消信号，任务实际运行实例订阅后取消自己的 context
	_ = s.coordinator.PublishCancel(context.Background(), id)
	t.Status = "cancelled"
	return s.Update(t)
}

// ===== 内部：异步提交与执行 =====

func (s *ffmpegServiceImpl) submit(kind, in, ext string, args []string, payload interface{}) (*dto.SubmitResponse, error) {
	id := idgen.NewTaskID()
	paramsJSON, _ := json.Marshal(payload)
	out := s.engine.OutputPath(id, ext)
	args = append(args, out) // 输出永远作为最后一个参数，且落在 outputDir 内

	task := &store.Task{
		ID: id, Kind: kind, Status: "pending", Progress: 0,
		InputPath: in, OutputPath: out, ParamsJSON: string(paramsJSON),
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := s.Create(task); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.cancel[id] = cancel

	job := executor.Job{
		TaskID: id, Kind: kind, Input: in, Output: out, Ext: ext, Args: args,
		Duration: s.engine.Duration(ctx, in),
	}
	// 通过执行器调度：local=进程内 goroutine；queue=投递外部 Worker（SCF 异步调用/消息队列）。
	// executeJob 是统一 handler，本地与外部 Worker 共用同一套执行逻辑。
	if err := s.executor.Submit(ctx, job, s.executeJob); err != nil {
		cancel()
		delete(s.cancel, id)
		if t, e := s.Get(id); e == nil {
			t.Status = "failed"
			t.Error = "任务调度失败: " + err.Error()
			_ = s.Update(t)
		}
		return nil, apperr.Business("任务调度失败: %v", err)
	}

	return &dto.SubmitResponse{
		TaskID: id, Status: "pending",
		Poll: map[string]string{
			"tool": "task_status",
			"args": fmt.Sprintf(`{"task_id":"%s"}`, id),
		},
		ResultSchema: map[string]string{
			"task_id": "string", "status": "string", "progress": "number",
			"output_path": "string", "download_url": "string", "error": "string",
		},
	}, nil
}

// executeJob 统一执行 handler：本地 LocalExecutor 与外部 QueueExecutor 的 Worker 共用。
// ctx 由调用方提供：local 为 WithCancel 上下文（支持本实例取消），queue 为 Worker 上下文。
func (s *ffmpegServiceImpl) executeJob(ctx context.Context, job executor.Job) error {
	defer func() {
		if cancel, ok := s.cancel[job.TaskID]; ok {
			cancel()
			delete(s.cancel, job.TaskID)
		}
		_ = s.coordinator.Unlock(context.Background(), job.TaskID) // 终态释放分布式锁
	}()
	// 分布式锁：多实例/重复投递时同一任务只被消费一次
	if ok, _ := s.coordinator.TryLock(context.Background(), job.TaskID, 0); !ok {
		log.Printf("[WORKER] task=%s 已被其他实例锁定，跳过重复执行", job.TaskID)
		return nil
	}
	t, _ := s.Get(job.TaskID)
	if t == nil {
		return fmt.Errorf("任务不存在: %s", job.TaskID)
	}
	t.Status = "running"
	_ = s.Update(t)

	_, err := s.engine.Run(ctx, job.TaskID, job.Args, job.Duration)

	t, _ = s.Get(job.TaskID)
	if t == nil {
		return nil
	}
	if err != nil {
		if ctx.Err() != nil && t.Status == "cancelled" {
			return nil // 已由 CancelTask 置为 cancelled
		}
		t.Status = "failed"
		t.Error = err.Error()
	} else {
		// 产物落存储：local 保留本地路径；cos 挂载零上传；cos/oss 上传模式走 HTTP PUT。
		ref, saveErr := s.storage.Save(context.Background(), job.Output, job.TaskID, job.Ext)
		if saveErr != nil {
			t.Status = "failed"
			t.Error = "产物存储失败: " + saveErr.Error()
			log.Printf("[STORAGE] save failed task=%s err=%v", job.TaskID, saveErr)
		} else {
			refJSON, _ := json.Marshal(ref)
			dlURL, urlErr := s.storage.DownloadURL(context.Background(), ref, s.signTTL)
			if urlErr != nil {
				log.Printf("[STORAGE] sign url failed task=%s err=%v", job.TaskID, urlErr)
			}
			t.Status = "done"
			t.Progress = 100
			t.OutputPath = job.Output
			t.StorageRef = string(refJSON)
			t.DownloadURL = dlURL
		}
	}
	return s.Update(t)
}

// ===== 工具函数 =====

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func overlayScale(scale string) string {
	if scale == "" {
		return "scale=200:-2"
	}
	return "scale=" + scale
}

// validateFilter 白名单：放行常见安全滤镜，阻断 file:/concat 协议注入。
func validateFilter(fc string) bool {
	lower := strings.ToLower(fc)
	for _, bad := range []string{"file:", "concat:", "http:", "https:", "subfile:", "movie="} {
		if strings.Contains(lower, bad) {
			return false
		}
	}
	// 仅允许字母数字、滤镜常用符号
	for _, r := range fc {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || strings.ContainsRune("=:[];,./_-+ ()'\"@", r)) {
			return false
		}
	}
	return true
}

func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}
