// Package store 数据访问层：统一 TaskStore 接口 + 多事实源实现。
// 上层（BaseService/FFmpegService）只依赖 TaskStore 接口，切换 SQLite/PG 零改动。
// 用标准库 database/sql + 社区驱动（modernc sqlite / jackc pgx），不依赖自研 DAO。
package store

import "time"

// Task 任务记录。FFmpeg 服务的核心持久化实体。
type Task struct {
	ID          string    `json:"task_id"`
	Kind        string    `json:"kind"`
	Status      string    `json:"status"` // pending | running | done | failed | cancelled
	Progress    int       `json:"progress"`
	InputPath   string    `json:"input_path"`
	OutputPath  string    `json:"output_path,omitempty"`
	ParamsJSON  string    `json:"params_json"`
	StorageRef  string    `json:"storage_ref,omitempty"`
	DownloadURL string    `json:"download_url,omitempty"`
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TaskStore 统一任务存储契约。SQLiteStore / PGStore / RedisCachedStore 均实现此接口。
// RedisCachedStore 是装饰器：包裹任一事实源，进度走 Redis、其余回源。
type TaskStore interface {
	Create(t *Task) error
	Update(t *Task) error
	Get(id string) (*Task, error)
	List(limit, offset int) ([]*Task, error)
	Delete(id string) error
	Close() error
}

// TaskStoreConfig 工厂配置。Backend: sqlite | pg；WithRedis 决定是否叠加 Redis 缓存层。
type TaskStoreConfig struct {
	Backend    string // sqlite | pg
	DBPath     string // sqlite 文件路径
	PGDSN      string // pgx 连接串
	PGMaxConns int32  // PG 连接池上限（务必配合数据库代理/PgBouncer）

	WithRedis      bool
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	CacheTTLSec    int // 终态缓存 TTL
	ProgressTTLSec int // 进度键 TTL
	KeyPrefix      string
}

func nowStr(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
