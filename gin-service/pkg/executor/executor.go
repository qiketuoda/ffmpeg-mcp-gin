// Package executor 任务执行器抽象：把"提交"与"执行"解耦，适配 Serverless 多实例。
// LocalExecutor：进程内异步（本地开发/CVM，与旧行为一致）。
// QueueExecutor：提交仅投递到外部队列/函数，由独立 Worker 执行（SCF 异步调用/消息队列骨架）。
// 上层 FFmpegService 只依赖 Executor 接口，切换零改动。
package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// Job 执行任务所需的全部信息（可序列化，跨进程传递）。
type Job struct {
	TaskID   string   `json:"task_id"`
	Kind     string   `json:"kind"`
	Input    string   `json:"input"`
	Output   string   `json:"output"`
	Ext      string   `json:"ext"`
	Args     []string `json:"args"`
	Duration float64  `json:"duration"`
}

// Handler 真正的执行逻辑，由 Service 注入（持有 engine/storage/store）。
type Handler func(ctx context.Context, job Job) error

// Executor 执行器契约。
type Executor interface {
	Submit(ctx context.Context, job Job, h Handler) error
	Name() string
}

// LocalExecutor 进程内 goroutine 执行（本地/CVM）。保留旧行为。
type LocalExecutor struct{}

func (LocalExecutor) Name() string { return "local" }

func (LocalExecutor) Submit(ctx context.Context, job Job, h Handler) error {
	go func() {
		c, cancel := context.WithCancel(context.WithoutCancel(ctx))
		defer cancel()
		if err := h(c, job); err != nil {
			log.Printf("[EXECUTOR] job=%s failed: %v", job.TaskID, err)
		}
	}()
	return nil
}

// QueueExecutor 提交即投递到外部执行端点（SCF 异步调用 / 消息队列 HTTP 桥）。
// 生产用法：SCF 主函数只负责 Submit 返回 task_id；Worker 函数收到 job 后调用同一个
// Handler（重建 engine/storage/store），执行完成后端状态由 RedisCachedStore 落 PG。
// 当前实现为 HTTP POST 骨架，指定 QUEUE_ENDPOINT 即生效；未配置时退化为 Local。
type QueueExecutor struct {
	Endpoint string
	Token    string
	Client   *http.Client
}

func (q *QueueExecutor) Name() string { return "queue" }

func (q *QueueExecutor) Submit(ctx context.Context, job Job, _ Handler) error {
	if q.Endpoint == "" {
		return fmt.Errorf("QueueExecutor 未配置 QUEUE_ENDPOINT")
	}
	b, err := json.Marshal(job)
	if err != nil {
		return err
	}
	// 用脱离请求生命周期的上下文：HTTP handler 返回会取消 ctx，投递不能随之失败
	dispatchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(dispatchCtx, http.MethodPost, q.Endpoint, strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if q.Token != "" {
		req.Header.Set("X-Worker-Token", q.Token)
	}
	client := q.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("queue submit http=%d", resp.StatusCode)
	}
	return nil
}

// NewExecutor 工厂：EXECUTOR=local|queue。queue 未配置端点时回退 local。
func NewExecutor(mode, endpoint, token string) Executor {
	if strings.EqualFold(mode, "queue") && endpoint != "" {
		return &QueueExecutor{Endpoint: endpoint, Token: token}
	}
	return LocalExecutor{}
}
