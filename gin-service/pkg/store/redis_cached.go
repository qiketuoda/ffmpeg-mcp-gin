package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// RedisCachedStore 装饰任一事实源（SQLite/PG）：
//   - 高频 Update（running + 进度变化）只写 Redis，避免 PG 写放大；
//   - 终态（done/failed/cancelled）回源事实源 + 写 Redis 缓存；
//   - Get 优先读终态缓存，未命中回源；List 始终回源（历史分页要权威数据）。
//
// 上层 FFmpegService 只看到 TaskStore 接口，无需感知缓存存在。
type RedisCachedStore struct {
	base   TaskStore
	rdb    *goredis.Client
	prefix string
	ttl    time.Duration
}

func NewRedisCachedStore(base TaskStore, rdb *goredis.Client, prefix string, ttlSec int) (*RedisCachedStore, error) {
	if base == nil || rdb == nil {
		return nil, fmt.Errorf("redis cached store: base/rdb 不能为空")
	}
	if prefix == "" {
		prefix = "ffmpeg"
	}
	if ttlSec <= 0 {
		ttlSec = 86400
	}
	return &RedisCachedStore{base: base, rdb: rdb, prefix: prefix, ttl: time.Duration(ttlSec) * time.Second}, nil
}

func (c *RedisCachedStore) cacheKey(id string) string { return c.prefix + ":task:" + id }

func isTerminal(status string) bool {
	switch status {
	case "done", "failed", "cancelled":
		return true
	}
	return false
}

func (c *RedisCachedStore) Create(t *Task) error {
	if err := c.base.Create(t); err != nil {
		return err
	}
	// pending 也写一份缓存，便于轮询立刻命中
	return c.writeCache(context.Background(), t)
}

func (c *RedisCachedStore) writeCache(ctx context.Context, t *Task) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, c.cacheKey(t.ID), b, c.ttl).Err()
}

// Update 是写放大治理的关键：running 中间态只更新 Redis 里的 progress，不落事实源。
func (c *RedisCachedStore) Update(t *Task) error {
	ctx := context.Background()
	if !isTerminal(t.Status) {
		// 非终态：合并缓存（保留 base 里已有字段），更新进度与状态
		cached, err := c.readCache(ctx, t.ID)
		if err == nil && cached != nil {
			cached.Progress = t.Progress
			cached.Status = t.Status
			cached.UpdatedAt = t.UpdatedAt
			return c.writeCache(ctx, cached)
		}
		// 缓存缺失则回源一次再写
		baseTask, err := c.base.Get(t.ID)
		if err == nil {
			baseTask.Progress = t.Progress
			baseTask.Status = t.Status
			return c.writeCache(ctx, baseTask)
		}
		return c.writeCache(ctx, t)
	}
	// 终态：一次落事实源 + 写缓存
	if err := c.base.Update(t); err != nil {
		return err
	}
	return c.writeCache(ctx, t)
}

func (c *RedisCachedStore) readCache(ctx context.Context, id string) (*Task, error) {
	b, err := c.rdb.Get(ctx, c.cacheKey(id)).Bytes()
	if err != nil {
		return nil, err
	}
	var t Task
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (c *RedisCachedStore) Get(id string) (*Task, error) {
	ctx := context.Background()
	if t, err := c.readCache(ctx, id); err == nil && isTerminal(t.Status) {
		return t, nil // 终态缓存可信
	}
	t, err := c.base.Get(id)
	if err != nil {
		return nil, err
	}
	// 非终态：用 Redis 里的实时进度覆盖（进度不落库）
	if !isTerminal(t.Status) {
		if p, e := c.rdb.Get(ctx, c.prefix+":progress:"+id).Int(); e == nil {
			t.Progress = p
			t.Status = "running"
		}
	}
	return t, nil
}

func (c *RedisCachedStore) List(limit, offset int) ([]*Task, error) {
	return c.base.List(limit, offset)
}

func (c *RedisCachedStore) Delete(id string) error {
	ctx := context.Background()
	_ = c.rdb.Del(ctx, c.cacheKey(id), c.prefix+":progress:"+id).Err()
	return c.base.Delete(id)
}

func (c *RedisCachedStore) Close() error { return c.base.Close() }

// NewTaskStore 工厂：根据配置组装事实源 + 可选 Redis 缓存层。
// Backend: sqlite | pg；WithRedis=true 时叠加 RedisCachedStore。
func NewTaskStore(cfg TaskStoreConfig) (TaskStore, error) {
	var base TaskStore
	var err error
	switch strings.ToLower(strings.TrimSpace(cfg.Backend)) {
	case "", "sqlite":
		base, err = NewSQLiteStore(cfg.DBPath)
	case "pg", "postgres", "postgresql":
		base, err = NewPGStore(cfg.PGDSN, cfg.PGMaxConns)
	default:
		return nil, fmt.Errorf("unsupported DB_BACKEND: %q (want sqlite|pg)", cfg.Backend)
	}
	if err != nil {
		return nil, err
	}
	if !cfg.WithRedis {
		return base, nil
	}
	rdb := goredis.NewClient(&goredis.Options{
		Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		base.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return NewRedisCachedStore(base, rdb, cfg.KeyPrefix, cfg.CacheTTLSec)
}
