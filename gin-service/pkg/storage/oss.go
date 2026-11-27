package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// OSSStore 阿里云 OSS 后端。
// 阿里云 FC 官方只支持挂载 NAS（NFS），不支持把 OSS 挂载为本地目录，
// 因此 OSS 读写必须走 API：
//   - Save: 标准 HTTP PUT + OSS V1 签名上传
//   - DownloadURL: OSS V1 预签名链接（私有 Bucket 也能下载）
//
// 全程零新增 SDK 依赖；如需官方 SDK 可在此文件内替换，接口不变。
type OSSStore struct {
	cfg        Config
	httpClient *http.Client
}

func NewOSSStore(cfg Config) (*OSSStore, error) {
	if cfg.OSSBucket == "" {
		return nil, fmt.Errorf("OSS_BUCKET is required when STORAGE_BACKEND=oss")
	}
	if cfg.OSSAccessKeyID == "" || cfg.OSSAccessKeySecret == "" {
		return nil, fmt.Errorf("OSS_ACCESS_KEY_ID/OSS_ACCESS_KEY_SECRET required when STORAGE_BACKEND=oss")
	}
	return &OSSStore{cfg: cfg, httpClient: &http.Client{Timeout: 5 * time.Minute}}, nil
}

func (s *OSSStore) Name() string { return "oss" }

func (s *OSSStore) Save(ctx context.Context, localPath, taskID, ext string) (*ObjectRef, error) {
	key := s.cfg.objectKey(taskID, ext)
	data, err := os.ReadFile(localPath)
	if err != nil {
		return nil, fmt.Errorf("read output: %w", err)
	}
	endpoint := strings.TrimPrefix(strings.TrimPrefix(s.cfg.OSSEndpoint, "https://"), "http://")
	resource := "/" + s.cfg.OSSBucket + "/" + strings.TrimPrefix(key, "/")
	now := time.Now().UTC().Format(http.TimeFormat)
	contentType := "application/octet-stream"
	sig := ossSign(s.cfg.OSSAccessKeySecret, "PUT", "", contentType, now, resource)
	auth := "OSS " + s.cfg.OSSAccessKeyID + ":" + sig

	url := fmt.Sprintf("https://%s.%s/%s", s.cfg.OSSBucket, endpoint, encodeKeyPath(key))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Date", now)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oss put: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("oss put status=%d body=%s", resp.StatusCode, string(body)[:min(len(body), 200)])
	}
	return &ObjectRef{
		Backend: "oss", TaskID: taskID, Key: key,
		Bucket: s.cfg.OSSBucket, Endpoint: s.cfg.OSSEndpoint, LocalPath: localPath,
	}, nil
}

func (s *OSSStore) DownloadURL(_ context.Context, ref *ObjectRef, ttl int) (string, error) {
	return ossPresignURL(s.cfg.OSSAccessKeyID, s.cfg.OSSAccessKeySecret, ref.Bucket, ref.Endpoint, ref.Key, ttl), nil
}

func (s *OSSStore) Delete(ctx context.Context, ref *ObjectRef) error {
	endpoint := strings.TrimPrefix(strings.TrimPrefix(ref.Endpoint, "https://"), "http://")
	resource := "/" + ref.Bucket + "/" + strings.TrimPrefix(ref.Key, "/")
	now := time.Now().UTC().Format(http.TimeFormat)
	sig := ossSign(s.cfg.OSSAccessKeySecret, "DELETE", "", "", now, resource)
	auth := "OSS " + s.cfg.OSSAccessKeyID + ":" + sig
	url := fmt.Sprintf("https://%s.%s/%s", ref.Bucket, endpoint, encodeKeyPath(ref.Key))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Date", now)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("oss delete status=%d", resp.StatusCode)
	}
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
