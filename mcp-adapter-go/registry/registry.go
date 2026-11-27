// Package registry 组合根：单点创建 BackendClient 与 MCPServer，bottom-up 注入。
// 遵循 gin-dependency-injection-pattern 的 registry.go 范式。
package registry

import (
	"fmt"
	"net/http"

	"github.com/mark3labs/mcp-go/server"

	"mcp-adapter-go/backend"
	"mcp-adapter-go/config"
	"mcp-adapter-go/tools"
)

var (
	backendClient *backend.Client
	mcpServer     *server.MCPServer
)

// Init 远端模式：MCP 通过 HTTP 转发到独立部署的能力层（多进程 / 跨语言复用场景）。
func Init(cfg *config.Config) error {
	return initWith(cfg, backend.NewClient(cfg.BackendBaseURL))
}

// InitLocal 单进程模式：注入能力层的 http.Handler，MCP 进程内直调，零网络跳转。
// 用于 Gin 能力层与 MCP 内嵌到同一个云函数、同一个进程。
func InitLocal(cfg *config.Config, h http.Handler) error {
	return initWith(cfg, backend.NewLocalClient(h))
}

func initWith(cfg *config.Config, bc *backend.Client) error {
	backendClient = bc

	mcpServer = server.NewMCPServer(
		"ffmpeg-mcp-go",
		"1.0.0",
		server.WithToolCapabilities(false),
		server.WithResourceCapabilities(true, true),
		server.WithPromptCapabilities(true),
	)

	if err := tools.RegisterAll(mcpServer, backendClient, cfg.FullTools); err != nil {
		return fmt.Errorf("register tools: %w", err)
	}
	return nil
}

func GetMCPServer() *server.MCPServer { return mcpServer }
func GetBackend() *backend.Client     { return backendClient }
