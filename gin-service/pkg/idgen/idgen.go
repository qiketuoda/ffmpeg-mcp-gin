package idgen

import "github.com/google/uuid"

// NewTaskID 任务 ID，前缀便于日志检索与 MCP resource URI 拼接。
func NewTaskID() string {
	return "t_" + uuid.NewString()[:12]
}
