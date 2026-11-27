package dto

import "time"

// TaskResponse 统一任务响应，MCP Tools 直接消费此契约。
type TaskResponse struct {
	TaskID     string `json:"task_id"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	Progress   int    `json:"progress"`
	OutputPath string `json:"output_path,omitempty"`
	Error      string `json:"error,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// SubmitResponse 异步提交响应，携带轮询指令，供 Agent 用 tasks/get 消费。
type SubmitResponse struct {
	TaskID       string            `json:"task_id"`
	Status       string            `json:"status"`
	Poll         map[string]string `json:"poll"`
	ResultSchema map[string]string `json:"result_schema"`
}

// ===== 全场景请求 DTO =====

type ProbeRequest struct {
	Path string `json:"path" binding:"required"`
}

type TranscodeRequest struct {
	Input        string `json:"input" binding:"required"`
	Format       string `json:"format"`
	VideoCodec   string `json:"video_codec"`
	AudioCodec   string `json:"audio_codec"`
	CRF          int    `json:"crf"`
	Preset       string `json:"preset"`
	VideoBitrate string `json:"video_bitrate"`
	Resolution   string `json:"resolution"`
	FPS          int    `json:"fps"`
}

type CutRequest struct {
	Input    string `json:"input" binding:"required"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Duration string `json:"duration"`
	Precise  bool   `json:"precise"`
}

type ConcatRequest struct {
	Inputs         []string `json:"inputs" binding:"required,min=2"`
	Reencode       bool     `json:"reencode"`
	AutoNormalize  bool     `json:"auto_normalize"`
	OutputExt      string   `json:"output_ext"`
}

type ThumbnailRequest struct {
	Input  string `json:"input" binding:"required"`
	Time   string `json:"time"`
	FPS    float64 `json:"fps"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	MaxFrames int `json:"max_frames"`
	Format string `json:"format"`
}

type ScaleRequest struct {
	Input  string `json:"input" binding:"required"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Fit    string `json:"fit"` // contain | cover | stretch
}

type OverlayRequest struct {
	Background string `json:"background" binding:"required"`
	Overlay    string `json:"overlay" binding:"required"`
	X          int    `json:"x"`
	Y          int    `json:"y"`
	Scale      string `json:"scale"`
	Loop       bool   `json:"loop"`
}

type SubtitleRequest struct {
	Input    string `json:"input" binding:"required"`
	Subtitle string `json:"subtitle" binding:"required"`
	Style    string `json:"style"`
	Encoding string `json:"encoding"`
}

type AudioRequest struct {
	Input      string  `json:"input" binding:"required"`
	Operation  string  `json:"operation" binding:"required"` // extract | mix | volume | silence_remove | normalize
	BgMusic    string  `json:"bg_music"`
	VolumeDB   float64 `json:"volume_db"`
	Threshold  float64 `json:"threshold"`
	TargetLUFS float64 `json:"target_lufs"`
	Codec      string  `json:"codec"`
}

type GIFRequest struct {
	Input  string `json:"input" binding:"required"`
	Start  string `json:"start"`
	Duration string `json:"duration"`
	FPS    int    `json:"fps"`
	Width  int    `json:"width"`
}

type FilterRequest struct {
	Input          string `json:"input" binding:"required"`
	FilterComplex  string `json:"filter_complex" binding:"required"`
	OutputExt      string `json:"output_ext"`
}

type QualityCheckRequest struct {
	Input string `json:"input" binding:"required"`
}

type TaskListQuery struct {
	Limit  int `form:"limit"`
	Offset int `form:"offset"`
}

type DownloadQuery struct {
	TaskID string `form:"task_id"`
	Path   string `form:"path"`
}

type CancelRequest struct {
	TaskID string `json:"task_id" binding:"required"`
}

// ToTaskResponse 实体转响应，供 Controller 层统一转换。
func ToTaskResponse(id, kind, status string, progress int, output, errMsg, created string) *TaskResponse {
	return &TaskResponse{
		TaskID: id, Kind: kind, Status: status, Progress: progress,
		OutputPath: output, Error: errMsg, CreatedAt: created,
	}
}

var _ = time.Time{}
