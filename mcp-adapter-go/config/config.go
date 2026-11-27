package config

import "os"

// Config MCP 适配层配置：通过 FFMPEG_API_BASE_URL 切换 Gin / FastAPI 后端。
type Config struct {
	BackendBaseURL string
	FullTools      bool
	HTTPHost       string
	HTTPPort       int
	MCPPath        string
}

func Load() *Config {
	return &Config{
		BackendBaseURL: envStr("FFMPEG_API_BASE_URL", "http://127.0.0.1:18080"),
		FullTools:      os.Getenv("MCP_FULL_TOOLS") == "1",
		HTTPHost:       envStr("MCP_HOST", "127.0.0.1"),
		HTTPPort:       envInt("MCP_PORT", 18091),
		MCPPath:        envStr("MCP_PATH", "/mcp"),
	}
}

func envStr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' {
			return d
		}
		n = n*10 + int(c-'0')
	}
	return n
}
