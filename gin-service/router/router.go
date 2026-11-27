package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func SetupRouter() *gin.Engine {
	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "ffmpeg-gin"})
	})

	api := r.Group("/api/v1")
	RegisterFFmpegRoutes(api)

	// 独立 Worker 端点：供 QueueExecutor 投递（SCF 异步调用/消息队列桥）
	RegisterWorkerRoutes(r)
	return r
}
