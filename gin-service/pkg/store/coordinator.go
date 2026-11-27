package store

import (
	"context"
	"fmt"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Coordinator Redis 协同层：进度、分布式锁、跨实例取消信号。
// 只有 pg+redis 后端才启用；sqlite 模式下由 NoopCoordinator 顶替，上层无感。
type Coordinator interface {
	SetProgress(ctx context.Context, taskID string, pct int) error
	GetProgress(ctx context.Context, taskID string) (int, error)
	TryLock(ctx context.Context, taskID string, ttl time.Duration) (bool, error)
	Unlock(ctx context.Context, taskID string) error
	PublishCancel(ctx context.Context, taskID string) error
	SubscribeCancel(ctx context.Context) *goredis.PubSub
	Close() error
}

// RedisCoordinator 基于 go-redis/v9。
type RedisCoordinator struct {
	client *goredis.Client
	prefix string
	ttl    time.Duration
}

func NewRedisCoordinator(addr, password string, db int, prefix string, ttlSec int) (*RedisCoordinator, error) {
	if addr == "" {
		return nil, fmt.Errorf("Redis addr 不能为空")
	}
	if prefix == "" {
		prefix = "ffmpeg"
	}
	if ttlSec <= 0 {
		ttlSec = 86400
	}
	c := goredis.NewClient(&goredis.Options{Addr: addr, Password: password, DB: db})
	if err := c.Ping(context.Background()).Err(); err != nil {
		c.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return &RedisCoordinator{client: c, prefix: prefix, ttl: time.Duration(ttlSec) * time.Second}, nil
}

func (r *RedisCoordinator) progressKey(id string) string { return r.prefix + ":progress:" + id }
func (r *RedisCoordinator) lockKey(id string) string     { return r.prefix + ":lock:" + id }
func (r *RedisCoordinator) cancelChan() string           { return r.prefix + ":cancel" }

func (r *RedisCoordinator) SetProgress(ctx context.Context, taskID string, pct int) error {
	return r.client.Set(ctx, r.progressKey(taskID), strconv.Itoa(pct), r.ttl).Err()
}

func (r *RedisCoordinator) GetProgress(ctx context.Context, taskID string) (int, error) {
	v, err := r.client.Get(ctx, r.progressKey(taskID)).Int()
	if err != nil {
		return 0, err
	}
	return v, nil
}

// TryLock 用 SET NX EX 保证同一任务只被一个 Worker 消费（防多实例重复执行）。
func (r *RedisCoordinator) TryLock(ctx context.Context, taskID string, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		ttl = r.ttl
	}
	return r.client.SetNX(ctx, r.lockKey(taskID), "1", ttl).Result()
}

func (r *RedisCoordinator) Unlock(ctx context.Context, taskID string) error {
	return r.client.Del(ctx, r.lockKey(taskID)).Err()
}

func (r *RedisCoordinator) PublishCancel(ctx context.Context, taskID string) error {
	return r.client.Publish(ctx, r.cancelChan(), taskID).Err()
}

func (r *RedisCoordinator) SubscribeCancel(ctx context.Context) *goredis.PubSub {
	return r.client.Subscribe(ctx, r.cancelChan())
}

func (r *RedisCoordinator) Client() *goredis.Client { return r.client }
func (r *RedisCoordinator) Close() error            { return r.client.Close() }

// NoopCoordinator 空实现：sqlite 本地开发用，行为退化为进程内（不跨实例）。
type NoopCoordinator struct{}

func (NoopCoordinator) SetProgress(context.Context, string, int) error { return nil }
func (NoopCoordinator) GetProgress(context.Context, string) (int, error) {
	return 0, fmt.Errorf("noop")
}
func (NoopCoordinator) TryLock(context.Context, string, time.Duration) (bool, error) {
	return true, nil
}
func (NoopCoordinator) Unlock(context.Context, string) error            { return nil }
func (NoopCoordinator) PublishCancel(context.Context, string) error     { return nil }
func (NoopCoordinator) SubscribeCancel(context.Context) *goredis.PubSub { return nil }
func (NoopCoordinator) Close() error                                    { return nil }
