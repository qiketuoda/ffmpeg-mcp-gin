package config

import (
	"os"
	"strconv"
	"strings"
)

// Config 全局配置，全部支持环境变量覆盖，便于 SCF/CVM 部署时注入。
type Config struct {
	ServerPort     int
	FFmpegBin      string
	FFprobeBin     string
	WorkDir        string
	OutputDir      string
	DBPath         string
	MaxConcurrency int
	TaskTimeoutSec int
	MaxFileSizeMB  int64
	AllowedDirs    []string

	// 对外可访问的服务根地址（自定义域名）。local 后端拼下载链接用；上云后配自定义域名。
	PublicBaseURL string
	// 产物存储：local | cos | oss，通过 STORAGE_BACKEND 冷切换。
	StorageBackend   string
	StorageKeyPrefix string
	StorageSignTTL   int
	// 腾讯云 COS
	COSBucket    string
	COSRegion    string
	COSSecretID  string
	COSSecretKey string
	COSMountDir  string
	// 阿里云 OSS
	OSSBucket          string
	OSSEndpoint        string
	OSSAccessKeyID     string
	OSSAccessKeySecret string

	// 任务数据层：DB_BACKEND=sqlite|pg；WITH_REDIS=1 叠加 Redis 协同层（进度/锁/跨实例取消）
	DBBackend      string
	PGDSN          string
	PGMaxConns     int
	WithRedis      bool
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	CacheTTLSec    int
	ProgressTTLSec int

	// 任务执行模型：EXECUTOR=local|queue；QUEUE_ENDPOINT 为 Worker 端点（SCF 异步/消息队列 HTTP 桥）
	ExecutorMode  string
	QueueEndpoint string
	QueueToken    string

	// 内嵌 MCP：MCP_ENABLED=1 时把 MCP Streamable HTTP 挂到同一 Gin engine（单云函数单进程）
	MCPEnabled bool
	MCPFullTools bool
	MCPPath    string
}

func Load() *Config {
	return &Config{
		ServerPort:     envInt("SERVER_PORT", 8080),
		FFmpegBin:      envStr("FFMPEG_BIN", "ffmpeg"),
		FFprobeBin:     envStr("FFPROBE_BIN", "ffprobe"),
		WorkDir:        envStr("WORK_DIR", "/tmp/ffmpeg-mcp/work"),
		OutputDir:      envStr("OUTPUT_DIR", "/tmp/ffmpeg-mcp/output"),
		DBPath:         envStr("DB_PATH", "/tmp/ffmpeg-mcp/tasks.db"),
		MaxConcurrency: envInt("MAX_CONCURRENCY", 4),
		TaskTimeoutSec: envInt("TASK_TIMEOUT_SEC", 600),
		MaxFileSizeMB:  int64(envInt("MAX_FILE_SIZE_MB", 500)),
		AllowedDirs:    strings.Split(envStr("ALLOWED_DIRS", "/tmp/ffmpeg-mcp"), ","),

		PublicBaseURL:      envStr("PUBLIC_BASE_URL", ""),
		StorageBackend:     envStr("STORAGE_BACKEND", "local"),
		StorageKeyPrefix:   envStr("STORAGE_KEY_PREFIX", "ffmpeg"),
		StorageSignTTL:     envInt("STORAGE_SIGN_TTL_SEC", 3600),
		COSBucket:          envStr("COS_BUCKET", ""),
		COSRegion:          envStr("COS_REGION", "ap-guangzhou"),
		COSSecretID:        envStr("COS_SECRET_ID", ""),
		COSSecretKey:       envStr("COS_SECRET_KEY", ""),
		COSMountDir:        envStr("COS_MOUNT_DIR", ""),
		OSSBucket:          envStr("OSS_BUCKET", ""),
		OSSEndpoint:        envStr("OSS_ENDPOINT", "oss-cn-hangzhou.aliyuncs.com"),
		OSSAccessKeyID:     envStr("OSS_ACCESS_KEY_ID", ""),
		OSSAccessKeySecret: envStr("OSS_ACCESS_KEY_SECRET", ""),

		DBBackend:      envStr("DB_BACKEND", "sqlite"),
		PGDSN:          envStr("PG_DSN", ""),
		PGMaxConns:     envInt("PG_MAX_CONNS", 5),
		WithRedis:      envStr("WITH_REDIS", "0") == "1",
		RedisAddr:      envStr("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:  envStr("REDIS_PASSWORD", ""),
		RedisDB:        envInt("REDIS_DB", 0),
		CacheTTLSec:    envInt("CACHE_TTL_SEC", 86400),
		ProgressTTLSec: envInt("PROGRESS_TTL_SEC", 86400),

		ExecutorMode:  envStr("EXECUTOR", "local"),
		QueueEndpoint: envStr("QUEUE_ENDPOINT", ""),
		QueueToken:    envStr("QUEUE_TOKEN", ""),

		MCPEnabled:   envStr("MCP_ENABLED", "1") == "1",
		MCPFullTools: envStr("MCP_FULL_TOOLS", "0") == "1",
		MCPPath:      envStr("MCP_PATH", "/mcp"),
	}
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
