// Package mcp 把 MCP 适配层内嵌到能力层进程：同一个 Gin engine、同一个端口。
// MCP 工具通过 backend 进程内直调访问能力层路由，零网络跳转；tools/register.go 完全复用。
package mcp

import (
	"github.com/gin-gonic/gin"
	mcpserver "github.com/mark3labs/mcp-go/server"

	mcpconfig "mcp-adapter-go/config"
	mcpregistry "mcp-adapter-go/registry"
)

// Attach 构建 MCPServer 并把 Streamable HTTP handler 挂到 Gin engine 的 path 路由。
// 传入同一个 engine 作为 backend 的直调 handler：MCP 工具调用 → engine.ServeHTTP →
// controller → service，全程进程内，不经过网络。
func Attach(r *gin.Engine, fullTools bool, path string) error {
	cfg := &mcpconfig.Config{
		BackendBaseURL: "", // 单进程模式不用
		FullTools:      fullTools,
		MCPPath:        path,
	}
	if err := mcpregistry.InitLocal(cfg, r); err != nil {
		return err
	}
	handler := mcpserver.NewStreamableHTTPServer(
		mcpregistry.GetMCPServer(),
		mcpserver.WithEndpointPath(path),
	)
	r.Any(path, gin.WrapH(handler))
	return nil
}
