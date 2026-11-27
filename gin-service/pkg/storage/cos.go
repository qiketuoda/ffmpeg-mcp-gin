package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// COSStore 腾讯云 COS 后端。
// 两种写入模式：
//  1. 挂载模式（cfg.COSMountDir 非空）：SCF 把 COS 挂载为本地目录，ffmpeg 直接写入，
//     Save 仅需校验文件存在 = no-op 上传，读写全程零 SDK；仅下载链接走签名。
//  2. 上传模式：ffmpeg 写本地临时目录，Save 用标准 HTTP PUT + COS V5 签名上传。
//
// 下载链接统一用 COS V5 预签名（也可用 COSPublicDomain 走公有读直链，见 cfg）。
type COSStore struct {
	cfg        Config
	httpClient *http.Client
}

func NewCOSStore(cfg Config) (*COSStore, error) {
	if cfg.COSBucket == "" {
		return nil, fmt.Errorf("COS_BUCKET is required when STORAGE_BACKEND=cos")
	}
	if cfg.COSMountDir == "" && (cfg.COSSecretID == "" || cfg.COSSecretKey == "") {
		return nil, fmt.Errorf("COS_SECRET_ID/COS_SECRET_KEY required in upload mode (or set COS_MOUNT_DIR)")
	}
	return &COSStore{cfg: cfg, httpClient: &http.Client{Timeout: 5 * time.Minute}}, nil
}

func (s *COSStore) Name() string { return "cos" }

func (s *COSStore) Save(ctx context.Context, localPath, taskID, ext string) (*ObjectRef, error) {
	key := s.cfg.objectKey(taskID, ext)
	ref := &ObjectRef{
		Backend: "cos", TaskID: taskID, Key: key,
		Bucket: s.cfg.COSBucket, Region: s.cfg.COSRegion, LocalPath: localPath,
	}

	// 挂载模式：产物已在挂载目录内（COS 的本地映射），无需上传。
	if s.cfg.COSMountDir != "" {
		abs, _ := filepath.Abs(localPath)
		mount, _ := filepath.Abs(s.cfg.COSMountDir)
		if abs != mount && !strings.HasPrefix(abs, mount+string(os.PathSeparator)) {
			return nil, fmt.Errorf("output %s is outside COS_MOUNT_DIR %s", abs, mount)
		}
		if _, err := os.Stat(localPath); err != nil {
			return nil, fmt.Errorf("cos mount stat: %w", err)
		}
		return ref, nil // 零 SDK 写入
	}

	// 上传模式：标准 HTTP PUT + V5 签名。
	data, err := os.ReadFile(localPath)
	if err != nil {
		return nil, fmt.Errorf("read output: %w", err)
	}
	now := time.Now().Unix()
	auth, _ := cosSign(s.cfg.COSSecretID, s.cfg.COSSecretKey, "put", key, now-60, now+600)
	url := fmt.Sprintf("https://%s/%s", cosHost(s.cfg.COSBucket, s.cfg.COSRegion), encodeKeyPath(key))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cos put: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("cos put status=%d", resp.StatusCode)
	}
	return ref, nil
}

func (s *COSStore) DownloadURL(_ context.Context, ref *ObjectRef, ttl int) (string, error) {
	return cosPresignURL(s.cfg.COSSecretID, s.cfg.COSSecretKey, ref.Bucket, ref.Region, ref.Key, ttl), nil
}

func (s *COSStore) Delete(ctx context.Context, ref *ObjectRef) error {
	if s.cfg.COSMountDir != "" {
		if err := os.Remove(ref.LocalPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	now := time.Now().Unix()
	auth, _ := cosSign(s.cfg.COSSecretID, s.cfg.COSSecretKey, "delete", ref.Key, now-60, now+600)
	url := fmt.Sprintf("https://%s/%s", cosHost(ref.Bucket, ref.Region), encodeKeyPath(ref.Key))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("cos delete status=%d", resp.StatusCode)
	}
	return nil
}
