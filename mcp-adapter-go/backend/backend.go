// Package backend MCP 适配层唯一外部依赖：只做 HTTP 转发，零业务逻辑。
// 对接 Gin / FastAPI 两版能力服务（接口路径对齐）。
package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	base string
	hc   *http.Client
}

func NewClient(base string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		hc:   &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *Client) do(method, path string, body interface{}, query map[string]string) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	u := c.base + "/api/v1/" + path
	if len(query) > 0 {
		q := url.Values{}
		for k, v := range query {
			q.Set(k, v)
		}
		u += "?" + q.Encode()
	}
	req, err := http.NewRequest(method, u, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("backend %s %s -> %d: %s", method, path, resp.StatusCode, string(data))
	}
	// Gin 契约 {code,message,data}：解包 data；FastAPI 直接返回数据体
	var envelope struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err == nil && envelope.Code != 0 {
		return nil, fmt.Errorf("backend error: %s", envelope.Message)
	}
	if err := json.Unmarshal(data, &envelope); err == nil && envelope.Data != nil && envelope.Code == 0 {
		return envelope.Data, nil
	}
	return data, nil
}

func (c *Client) Post(path string, body interface{}) ([]byte, error) {
	return c.do(http.MethodPost, path, body, nil)
}
func (c *Client) Get(path string, query map[string]string) ([]byte, error) {
	return c.do(http.MethodGet, path, nil, query)
}
func (c *Client) Delete(path string) ([]byte, error) {
	return c.do(http.MethodDelete, path, nil, nil)
}
