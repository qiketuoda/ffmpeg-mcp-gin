package main

import (
	"fmt"
	"log"

	"ffmpeg-mcp/gin-service/config"
	"ffmpeg-mcp/gin-service/registry"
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
	addr := fmt.Sprintf(":%d", cfg.ServerPort)
	log.Printf("ffmpeg-gin service listening on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
