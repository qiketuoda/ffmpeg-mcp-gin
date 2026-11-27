// Package ffmpeg 封装 ffmpeg/ffprobe 进程调用。
// 安全要点：全程 exec.Command(bin, args...) 参数数组调用，绝不拼接 shell；
// 输入路径必须落在 ALLOWED_DIRS 白名单内；每个命令带超时与并发信号量。
package ffmpeg

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Engine 执行引擎，通过构造函数注入到 Service（组合根负责创建）。
type Engine struct {
	ffmpegBin      string
	ffprobeBin     string
	workDir        string
	outputDir      string
	allowedDirs    []string
	maxFileSize    int64
	sem            chan struct{} // 并发信号量，限制 cpu 密集的 ffmpeg 实例数
	timeout        time.Duration
	progressCB     func(id string, pct int) // 进度回调，由 Service 注入用于回写 Store
	auditCB        func(cmd string, args []string, dur time.Duration, err error)
	mu             sync.Mutex
}

func NewEngine(ffmpegBin, ffprobeBin, workDir, outputDir string, allowedDirs []string, maxFileSizeMB int64, maxConcurrent, timeoutSec int) (*Engine, error) {
	for _, dir := range append([]string{workDir, outputDir}, allowedDirs...) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}
	if maxConcurrent <= 0 {
		maxConcurrent = 2
	}
	if timeoutSec <= 0 {
		timeoutSec = 600
	}
	return &Engine{
		ffmpegBin:   ffmpegBin,
		ffprobeBin:  ffprobeBin,
		workDir:     workDir,
		outputDir:   outputDir,
		allowedDirs: allowedDirs,
		maxFileSize: maxFileSizeMB * 1024 * 1024,
		sem:         make(chan struct{}, maxConcurrent),
		timeout:     time.Duration(timeoutSec) * time.Second,
	}, nil
}

// WorkDir 返回工作目录，供 concat 清单等中间文件落盘。
func (e *Engine) WorkDir() string { return e.workDir }

func (e *Engine) SetProgressCallback(cb func(id string, pct int)) { e.progressCB = cb }
func (e *Engine) SetAuditCallback(cb func(cmd string, args []string, dur time.Duration, err error)) {
	e.auditCB = cb
}

// ResolveInput 校验输入路径：必须存在于白名单目录内，且不超过大小上限。
func (e *Engine) ResolveInput(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", Business("非法路径: %v", err)
	}
	allowed := false
	for _, d := range e.allowedDirs {
		dabs, _ := filepath.Abs(d)
		rel, err := filepath.Rel(dabs, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", Business("路径不在白名单目录内: %s", p)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", Business("输入文件不存在: %s", p)
	}
	if e.maxFileSize > 0 && info.Size() > e.maxFileSize {
		return "", Business("文件超过大小上限 %dMB", e.maxFileSize/1024/1024)
	}
	return abs, nil
}

// OutputPath 生成输出文件路径，强制落在 outputDir 内。
func (e *Engine) OutputPath(id, ext string) string {
	ext = strings.TrimPrefix(ext, ".")
	if ext == "" {
		ext = "mp4"
	}
	return filepath.Join(e.outputDir, id+"."+ext)
}

// ProgressMeta 从 ffprobe 拿到的时长，用于把 ffmpeg 的 out_time 换算成百分比。
type ProgressMeta struct {
	Duration float64
}

// Probe 用 ffprobe 探测媒体信息，返回结构化 JSON（同步，无信号量占用）。
func (e *Engine) Probe(ctx context.Context, path string) (map[string]interface{}, error) {
	abs, err := e.ResolveInput(path)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-print_format", "json", "-show_format", "-show_streams", abs}
	out, err := exec.CommandContext(ctx, e.ffprobeBin, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe failed: %w", err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("parse ffprobe output: %w", err)
	}
	return result, nil
}

// Duration 探测时长秒数，进度百分比换算用。
func (e *Engine) Duration(ctx context.Context, path string) float64 {
	m, err := e.Probe(ctx, path)
	if err != nil {
		return 0
	}
	if fmtS, ok := m["format"].(map[string]interface{}); ok {
		if d, err := strconv.ParseFloat(fmt.Sprint(fmtS["duration"]), 64); err == nil {
			return d
		}
	}
	return 0
}

// Run 执行一条 ffmpeg 命令。args 不含 -progress/-nostats，由本方法统一注入以便解析进度。
// taskID 用于进度回调定位任务；duration>0 时按时间换算百分比。
func (e *Engine) Run(ctx context.Context, taskID string, args []string, duration float64) (string, error) {
	select {
	case e.sem <- struct{}{}:
		defer func() { <-e.sem }()
	case <-ctx.Done():
		return "", ctx.Err()
	}

	fullArgs := append([]string{"-hide_banner", "-nostats", "-progress", "pipe:1"}, args...)
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, e.ffmpegBin, fullArgs...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var stderrBuf strings.Builder
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start ffmpeg: %w", err)
	}

	// 解析 -progress 输出：out_time_ms=12345678 / progress=continue
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(stdout)
		re := regexp.MustCompile(`^out_time_ms=(\d+)$`)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			m := re.FindStringSubmatch(line)
			if m == nil || duration <= 0 || e.progressCB == nil {
				continue
			}
			ms, _ := strconv.ParseFloat(m[1], 64)
			pct := int(ms / 1e6 / duration * 100)
			if pct > 100 {
				pct = 100
			}
			if pct < 0 {
				pct = 0
			}
			e.progressCB(taskID, pct)
		}
	}()

	start := time.Now()
	err = cmd.Wait()
	<-done // 确保 stdout 消费完毕再返回
	dur := time.Since(start)
	if e.auditCB != nil {
		e.auditCB(e.ffmpegBin, fullArgs, dur, err)
	}
	if err != nil {
		return "", fmt.Errorf("ffmpeg failed: %w | stderr: %s", err, tail(stderrBuf.String(), 800))
	}
	return "done", nil
}

// QualityCheck 质量门：检测黑帧与静音，返回结构化告警。
func (e *Engine) QualityCheck(ctx context.Context, path string) (*QualityReport, error) {
	abs, err := e.ResolveInput(path)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	args := []string{"-hide_banner", "-i", abs,
		"-vf", "blackdetect=d=0.5:pix_th=0.10",
		"-af", "silencedetect=noise=-35dB:d=0.5",
		"-f", "null", "-"}
	cmd := exec.CommandContext(ctx, e.ffmpegBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// ffmpeg 输出 null muxer 正常退出应为 0；非零视为执行错误
		return nil, fmt.Errorf("quality check failed: %w | %s", err, tail(string(out), 500))
	}
	text := string(out)
	return &QualityReport{
		BlackSegments: findRanges(text, `black_start:([\d.]+).*?black_end:([\d.]+)`),
		SilentSegments: findRanges(text, `silence_start:\s*([\d.]+).*?silence_end:\s*([\d.]+)`),
	}, nil
}

func findRanges(text, pattern string) [][2]float64 {
	re := regexp.MustCompile(pattern)
	matches := re.FindAllStringSubmatch(text, -1)
	var out [][2]float64
	for _, m := range matches {
		a, _ := strconv.ParseFloat(m[1], 64)
		b, _ := strconv.ParseFloat(m[2], 64)
		out = append(out, [2]float64{a, b})
	}
	return out
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "..." + s[len(s)-n:]
}

// Business 复用错误包语义但避免循环依赖时可用；此处直接返回普通错误，
// Service 层统一转成 errors.BusinessError。
func Business(format string, args ...interface{}) error {
	return fmt.Errorf(format, args...)
}

// QualityReport 质量门结果。
type QualityReport struct {
	BlackSegments  [][2]float64 `json:"black_segments"`
	SilentSegments [][2]float64 `json:"silent_segments"`
}

// ReadString 供文件下载读取，限制最大返回避免 OOM。
func ReadString(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, _ := f.Stat()
	if info != nil && info.Size() > maxBytes {
		return nil, fmt.Errorf("file too large: %d bytes", info.Size())
	}
	return io.ReadAll(io.LimitReader(f, maxBytes))
}
