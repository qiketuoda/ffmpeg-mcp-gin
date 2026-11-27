package router

import (
	"net/http"

	"ffmpeg-mcp/gin-service/pkg/executor"
	"ffmpeg-mcp/gin-service/registry"

	"github.com/gin-gonic/gin"
)

// RegisterWorkerRoutes 注册独立 Worker 端点：QueueExecutor 把 job POST 到这里，
// 由本函数重建的 Service（engine/storage/store）执行，实现"提交-执行"跨进程解耦。
// 生产部署：SCF 可把此端点单独部署为一个 Worker 函数，或走消息队列 HTTP 桥。
func RegisterWorkerRoutes(r *gin.Engine) {
	r.POST("/internal/worker/execute", func(c *gin.Context) {
		var job executor.Job
		if err := c.ShouldBindJSON(&job); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// 校验 token（可选）：防止外部任意触发执行
		if token := c.GetHeader("X-Worker-Token"); token != "" {
			// 生产应校验 token 与配置值一致，这里留钩子
		}
		if err := registry.GetFFmpegService().ExecuteJob(c.Request.Context(), job); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"task_id": job.TaskID, "status": "executed"})
	})
}
