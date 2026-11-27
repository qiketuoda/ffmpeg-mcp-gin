package storage

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// strings 用于 TrimRight；url 用于转义 taskID。

// LocalStore 本地文件后端：产物留在 OUTPUT_DIR，下载链接指向本服务的 /download 端点。
// 适合本地开发/CVM；Serverless 多实例不共享磁盘，生产上云应切 cos/oss。
type LocalStore struct {
	cfg Config
}

func NewLocalStore(cfg Config) (*LocalStore, error) {
	return &LocalStore{cfg: cfg}, nil
}

func (s *LocalStore) Name() string { return "local" }

func (s *LocalStore) Save(_ context.Context, localPath, taskID, ext string) (*ObjectRef, error) {
	if _, err := os.Stat(localPath); err != nil {
		return nil, fmt.Errorf("local store stat: %w", err)
	}
	return &ObjectRef{Backend: "local", TaskID: taskID, Key: s.cfg.objectKey(taskID, ext), LocalPath: localPath}, nil
}

func (s *LocalStore) DownloadURL(_ context.Context, ref *ObjectRef, _ int) (string, error) {
	base := strings.TrimRight(s.cfg.PublicBaseURL, "/")
	return base + "/api/v1/tasks/" + url.PathEscape(ref.TaskID) + "/download", nil
}

func (s *LocalStore) Delete(_ context.Context, ref *ObjectRef) error {
	if ref.LocalPath == "" {
		return nil
	}
	if err := os.Remove(ref.LocalPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
