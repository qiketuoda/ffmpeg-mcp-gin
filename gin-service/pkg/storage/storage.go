// Package storage 产物存储适配层：统一接口 + 工厂，通过 STORAGE_BACKEND 切换 local/cos/oss。
// 设计目标：能力层代码不感知底层是本地磁盘、腾讯云 COS 还是阿里云 OSS。
package storage

import (
	"context"
	"fmt"
	"strings"
)

// ObjectRef 对象引用，屏蔽三家后端的差异。序列化进任务结果的 result 中。
type ObjectRef struct {
	Backend   string `json:"backend"` // local | cos | oss
	TaskID    string `json:"task_id"` // 任务 ID，local 后端拼下载链接用
	Bucket    string `json:"bucket,omitempty"`
	Key       string `json:"key"`                  // 对象 key（含前缀）
	Region    string `json:"region,omitempty"`     // COS 地域
	Endpoint  string `json:"endpoint,omitempty"`   // OSS endpoint
	LocalPath string `json:"local_path,omitempty"` // local 后端的本地绝对路径
}

// ObjectStore 统一产物存储接口。
// Save: 把 ffmpeg 产物落到后端；DownloadURL: 生成可下载链接（签名或本地代理）。
type ObjectStore interface {
	Name() string
	Save(ctx context.Context, localPath, taskID, ext string) (*ObjectRef, error)
	DownloadURL(ctx context.Context, ref *ObjectRef, ttlSec int) (string, error)
	Delete(ctx context.Context, ref *ObjectRef) error
}

// Config 存储层配置，全部由环境变量注入（见 config/config.go）。
type Config struct {
	Backend       string // local | cos | oss
	PublicBaseURL string // 对外可见的服务根地址（自定义域名），local 后端拼下载链接用
	KeyPrefix     string // 对象 key 前缀，默认 ffmpeg/
	SignTTL       int    // 预签名有效期（秒），默认 3600

	// 腾讯云 COS
	COSBucket    string
	COSRegion    string
	COSSecretID  string
	COSSecretKey string
	COSMountDir  string // SCF 挂载 COS 的本地目录；非空则 Save 为 no-op（写入即写 COS）

	// 阿里云 OSS
	OSSBucket          string
	OSSEndpoint        string // 如 oss-cn-hangzhou.aliyuncs.com
	OSSAccessKeyID     string
	OSSAccessKeySecret string
}

// NewStore 工厂：单环境变量切换后端。返回Err 便于组合根 fail-fast。
func NewStore(cfg Config) (ObjectStore, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Backend)) {
	case "", "local":
		return NewLocalStore(cfg)
	case "cos":
		return NewCOSStore(cfg)
	case "oss":
		return NewOSSStore(cfg)
	default:
		return nil, fmt.Errorf("unsupported STORAGE_BACKEND: %q (want local|cos|oss)", cfg.Backend)
	}
}

// objectKey 由 taskID + ext 生成确定性对象 key，避免改 DB schema。
func (c Config) objectKey(taskID, ext string) string {
	ext = strings.TrimPrefix(ext, ".")
	if ext == "" {
		ext = "mp4"
	}
	prefix := strings.Trim(c.KeyPrefix, "/")
	if prefix == "" {
		return taskID + "." + ext
	}
	return prefix + "/" + taskID + "." + ext
}
