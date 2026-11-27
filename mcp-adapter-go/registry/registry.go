// Package registry 组合根：单点创建 BackendClient 与 MCPServer，bottom-up 注入。
// 遵循 gin-dependency-injection-pattern 的 registry.go 范式。
package registry

import (
	"fmt"

	"github.com/mark3labs/mcp-go/server"

	"mcp-adapter-go/backend"
	"mcp-adapter-go/config"
	"mcp-adapter-go/tools"
)

var (
	backendClient *backend.Client
	mcpServer     *server.MCPServer
)

// Init 统一初始化：BackendClient → Tools/Resources/Prompts → MCPServer。
func Init(cfg *config.Config) error {
	backendClient = backend.NewClient(cfg.BackendBaseURL)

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
