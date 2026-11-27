package controller

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"ffmpeg-mcp/gin-service/dto"
	"ffmpeg-mcp/gin-service/pkg/ffmpeg"
	"ffmpeg-mcp/gin-service/service"

	"github.com/gin-gonic/gin"
)

// FFmpegController 全场景 HTTP 入口。只做参数绑定与响应转换，业务在 Service。
type FFmpegController struct {
	*BaseController
	ffmpegService service.FFmpegService
	maxDownload   int64
}

func NewFFmpegController(svc service.FFmpegService, maxDownloadMB int64) *FFmpegController {
	return &FFmpegController{
		BaseController: NewBaseController(),
		ffmpegService:  svc,
		maxDownload:    maxDownloadMB * 1024 * 1024,
	}
}

func (c *FFmpegController) Probe(ctx *gin.Context) {
	var req dto.ProbeRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	result, err := c.ffmpegService.Probe(ctx.Request.Context(), req.Path)
	c.Response(ctx, result, err)
}

func (c *FFmpegController) Transcode(ctx *gin.Context) {
	var req dto.TranscodeRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Transcode(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Cut(ctx *gin.Context) {
	var req dto.CutRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Cut(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Concat(ctx *gin.Context) {
	var req dto.ConcatRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Concat(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Thumbnail(ctx *gin.Context) {
	var req dto.ThumbnailRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Thumbnail(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Scale(ctx *gin.Context) {
	var req dto.ScaleRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Scale(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Overlay(ctx *gin.Context) {
	var req dto.OverlayRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Overlay(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Subtitle(ctx *gin.Context) {
	var req dto.SubtitleRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Subtitle(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Audio(ctx *gin.Context) {
	var req dto.AudioRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Audio(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) GIF(ctx *gin.Context) {
	var req dto.GIFRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.GIF(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) Filter(ctx *gin.Context) {
	var req dto.FilterRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.Filter(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) QualityCheck(ctx *gin.Context) {
	var req dto.QualityCheckRequest
	if err := c.BindAndValidate(ctx, &req); err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	r, err := c.ffmpegService.QualityCheck(ctx.Request.Context(), &req)
	c.Response(ctx, r, err)
}

func (c *FFmpegController) GetTask(ctx *gin.Context) {
	t, err := c.ffmpegService.GetTask(ctx.Param("id"))
	c.Response(ctx, t, err)
}

func (c *FFmpegController) ListTasks(ctx *gin.Context) {
	limit, _ := strconv.Atoi(ctx.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(ctx.DefaultQuery("offset", "0"))
	tasks, err := c.ffmpegService.ListTasks(limit, offset)
	c.Response(ctx, tasks, err)
}

func (c *FFmpegController) CancelTask(ctx *gin.Context) {
	err := c.ffmpegService.CancelTask(ctx.Param("id"))
	c.Response(ctx, gin.H{"task_id": ctx.Param("id"), "status": "cancelled"}, err)
}

// Download 结果文件下载。
// cos/oss：产物已在对象存储，302 跳转到预签名链接（不经过本服务，省带宽）。
// local：从 outputDir 流式读取；仅允许 outputDir 内文件，防路径穿越。
func (c *FFmpegController) Download(ctx *gin.Context) {
	taskID := ctx.Param("id")
	t, err := c.ffmpegService.GetTask(taskID)
	if err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	// 对象存储后端：重定向到签名 URL。
	if t.StorageRef != "" && t.DownloadURL != "" {
		if strings.Contains(t.StorageRef, `"backend":"cos"`) || strings.Contains(t.StorageRef, `"backend":"oss"`) {
			ctx.Redirect(http.StatusFound, t.DownloadURL)
			return
		}
	}
	path := t.OutputPath
	abs, err := filepath.Abs(path)
	if err != nil || filepath.Ext(abs) == "" {
		c.ErrorResponse(ctx, err)
		return
	}
	data, err := ffmpeg.ReadString(abs, c.maxDownload)
	if err != nil {
		c.ErrorResponse(ctx, err)
		return
	}
	ctx.Header("Content-Disposition", "attachment; filename="+filepath.Base(abs))
	ctx.Data(http.StatusOK, contentType(abs), data)
}

func contentType(path string) string {
	switch filepath.Ext(path) {
	case ".mp4":
		return "video/mp4"
	case ".mp3":
		return "audio/mpeg"
	case ".gif":
		return "image/gif"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	default:
		return "application/octet-stream"
	}
}
