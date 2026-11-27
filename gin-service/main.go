package main

import (
	"fmt"
	"log"

	"ffmpeg-mcp/gin-service/config"
	"ffmpeg-mcp/gin-service/registry"
	"ffmpeg-mcp/gin-service/mcp"
	"ffmpeg-mcp/gin-service/router"
)

func main() {
	cfg := config.Load()

	// 关键步骤：调用 registry.Init() 触发全链路依赖注入
	if err := registry.Init(cfg); err != nil {
		log.Fatalf("Failed to initialize registry: %v", err)
	}
	defer registry.Close()

	r := router.SetupRouter()

	// 内嵌 MCP：与能力层共用同一 engine / 端口。MCP 工具进程内直调 service，零网络跳转。
	if cfg.MCPEnabled {
		if err := mcp.Attach(r, cfg.MCPFullTools, cfg.MCPPath); err != nil {
			log.Fatalf("attach mcp: %v", err)
		}
		log.Printf("embedded MCP mounted at %s (fullTools=%v)", cfg.MCPPath, cfg.MCPFullTools)
	}
	addr := fmt.Sprintf(":%d", cfg.ServerPort)
	log.Printf("ffmpeg-gin service listening on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
