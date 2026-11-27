package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/mark3labs/mcp-go/server"

	"mcp-adapter-go/config"
	"mcp-adapter-go/registry"
)

func main() {
	transport := flag.String("transport", "stdio", "传输方式：stdio 或 streamable-http")
	flag.Parse()

	cfg := config.Load()
	if err := registry.Init(cfg); err != nil {
		log.Fatalf("init registry: %v", err)
	}
	mcpSrv := registry.GetMCPServer()

	log.Printf("FFmpeg MCP Server(Go): transport=%s backend=%s fullTools=%v",
		*transport, cfg.BackendBaseURL, cfg.FullTools)

	switch *transport {
	case "stdio":
		if err := server.ServeStdio(mcpSrv); err != nil {
			log.Fatalf("stdio server: %v", err)
		}
	case "streamable-http":
		// 2026 规范：只绑 127.0.0.1，固定 /mcp 端点，防 DNS 重绑定
		httpSrv := server.NewStreamableHTTPServer(
			mcpSrv,
			server.WithEndpointPath(cfg.MCPPath),
			server.WithHTTPContextFunc(func(ctx context.Context, r *http.Request) context.Context {
				return ctx
			}),
		)
		addr := fmt.Sprintf("%s:%d", cfg.HTTPHost, cfg.HTTPPort)
		log.Printf("listening on http://%s%s", addr, cfg.MCPPath)
		if err := http.ListenAndServe(addr, httpSrv); err != nil {
			log.Fatalf("http server: %v", err)
		}
	default:
		log.Fatalf("unknown transport: %s", *transport)
	}
}
