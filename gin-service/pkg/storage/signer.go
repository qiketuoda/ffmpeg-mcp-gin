package storage

// 预签名 URL 用标准库实现（HMAC-SHA1），不引入云厂商 SDK：
//   - COS 签名 V5（q-sign-algorithm=sha1）
//   - OSS 签名 V1（Authorization / 预签名 query）
// 这样两版服务保持零新增 Go 依赖、vendor 体积不变，且签名逻辑可单测。

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func hmacSHA1(key, data string) []byte {
	h := hmac.New(sha1.New, []byte(key))
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// encodeKeyPath 对对象 key 逐段编码，保留 '/' 分隔符（path 语义）。
func encodeKeyPath(key string) string {
	parts := strings.Split(strings.TrimPrefix(key, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// ===== 腾讯云 COS 签名 V5 =====

// cosSign 生成 COS V5 Authorization 查询串。
// 不签具体 header（q-header-list 留空），规避代理/网关改写 header 导致签名失效。
func cosSign(secretID, secretKey, method, key string, start, end int64) (string, string) {
	keyTime := fmt.Sprintf("%d;%d", start, end)
	signKey := hex.EncodeToString(hmacSHA1(secretKey, keyTime))
	uri := "/" + encodeKeyPath(key)
	httpString := fmt.Sprintf("%s\n%s\n%s\n%s\n", strings.ToLower(method), uri, "", "")
	stringToSign := "sha1\n" + keyTime + "\n" + sha1Hex(httpString) + "\n"
	signature := hex.EncodeToString(hmacSHA1(signKey, stringToSign))
	auth := fmt.Sprintf(
		"q-sign-algorithm=sha1&q-ak=%s&q-sign-time=%s&q-key-time=%s&q-header-list=&q-url-param-list=&q-signature=%s",
		secretID, keyTime, keyTime, signature,
	)
	return auth, keyTime
}

// cosHost 默认外网 V5 域名；region 为空时用默认。
func cosHost(bucket, region string) string {
	if region == "" {
		region = "ap-guangzhou"
	}
	return fmt.Sprintf("%s.cos.%s.myqcloud.com", bucket, region)
}

// cosPresignURL 生成 COS 预签名下载链接。
func cosPresignURL(secretID, secretKey, bucket, region, key string, ttlSec int) string {
	if ttlSec <= 0 {
		ttlSec = 3600
	}
	now := time.Now().Unix()
	auth, _ := cosSign(secretID, secretKey, "get", key, now-60, now+int64(ttlSec))
	return fmt.Sprintf("https://%s/%s?%s", cosHost(bucket, region), encodeKeyPath(key), auth)
}

// ===== 阿里云 OSS 签名 V1 =====

// ossSign 生成 OSS V1 签名（base64 HMAC-SHA1）。
// canonicalizedResource 形如 /bucket/key；预签名把 Date 位置换成 Expires。
func ossSign(accessKeySecret, verb, contentMD5, contentType, date, canonicalizedResource string) string {
	stringToSign := verb + "\n" + contentMD5 + "\n" + contentType + "\n" + date + "\n" + canonicalizedResource
	return base64.StdEncoding.EncodeToString(hmacSHA1(accessKeySecret, stringToSign))
}

// ossPresignURL 生成 OSS 预签名下载链接（query 签名模式，兼容私有 Bucket）。
func ossPresignURL(accessKeyID, accessKeySecret, bucket, endpoint, key string, ttlSec int) string {
	if ttlSec <= 0 {
		ttlSec = 3600
	}
	if endpoint == "" {
		endpoint = "oss-cn-hangzhou.aliyuncs.com"
	}
	endpoint = strings.TrimPrefix(endpoint, "https://")
	endpoint = strings.TrimPrefix(endpoint, "http://")
	expires := strconv.FormatInt(time.Now().Unix()+int64(ttlSec), 10)
	resource := "/" + bucket + "/" + strings.TrimPrefix(key, "/")
	sig := ossSign(accessKeySecret, "GET", "", "", expires, resource)
	q := url.Values{}
	q.Set("OSSAccessKeyId", accessKeyID)
	q.Set("Expires", expires)
	q.Set("Signature", sig)
	return fmt.Sprintf("https://%s.%s/%s?%s", bucket, endpoint, encodeKeyPath(key), q.Encode())
}
