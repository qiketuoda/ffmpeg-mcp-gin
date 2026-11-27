package router

import (
	"ffmpeg-mcp/gin-service/registry"

	"github.com/gin-gonic/gin"
)

// RegisterFFmpegRoutes 注册全场景接口。Controller 实例从组合根获取，符合 Gin DI 范式。
func RegisterFFmpegRoutes(r *gin.RouterGroup) {
	ctrl := registry.GetFFmpegController()

	// 同步能力
	r.POST("/probe", ctrl.Probe)
	r.POST("/quality-check", ctrl.QualityCheck)

	// 异步能力（返回 task_id）
	r.POST("/transcode", ctrl.Transcode)
	r.POST("/cut", ctrl.Cut)
	r.POST("/concat", ctrl.Concat)
	r.POST("/thumbnail", ctrl.Thumbnail)
	r.POST("/scale", ctrl.Scale)
	r.POST("/overlay", ctrl.Overlay)
	r.POST("/subtitle", ctrl.Subtitle)
	r.POST("/audio", ctrl.Audio)
	r.POST("/gif", ctrl.GIF)
	r.POST("/filter", ctrl.Filter)

	// 任务管理
	r.GET("/tasks", ctrl.ListTasks)
	r.GET("/tasks/:id", ctrl.GetTask)
	r.DELETE("/tasks/:id", ctrl.CancelTask)
	r.GET("/tasks/:id/download", ctrl.Download)
}
