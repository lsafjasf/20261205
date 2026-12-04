// Package client 是本地 mock 控制面的 Go 标准库 HTTP 客户端。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"tenantdeactivate/internal/mock"
)

// Client 调用本地 mock 的 REST 接口。
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// APIError 表示 mock 返回非 2xx。
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("mock API %s %s 失败: HTTP %d %s", e.Method, e.Path, e.StatusCode, e.Message)
}

// New 创建客户端，baseURL 形如 http://127.0.0.1:18080。
func New(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		HTTP:    &http.Client{Timeout: 15 * time.Second},
	}
}

type listResponse[T any] struct {
	TenantID string `json:"tenant_id"`
	Items    []T    `json:"items"`
}

// ListAPIKeys 获取租户的 API Key 样例。
func (c *Client) ListAPIKeys(ctx context.Context, tenantID string) ([]mock.APIKey, error) {
	var resp listResponse[mock.APIKey]
	if err := c.get(ctx, fmt.Sprintf("/v1/tenants/%s/api-keys", tenantID), &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// DisableAPIKey 停用指定 API Key（幂等：已停用也返回成功）。
func (c *Client) DisableAPIKey(ctx context.Context, id string) (*mock.APIKey, error) {
	var key mock.APIKey
	body := map[string]string{"reason": "tenant_deactivation"}
	if err := c.post(ctx, fmt.Sprintf("/v1/api-keys/%s/disable", id), body, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// ListModelPermissions 获取租户的模型权限样例。
func (c *Client) ListModelPermissions(ctx context.Context, tenantID string) ([]mock.ModelPermission, error) {
	var resp listResponse[mock.ModelPermission]
	if err := c.get(ctx, fmt.Sprintf("/v1/tenants/%s/model-permissions", tenantID), &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// RevokeModelPermission 撤销指定模型权限（幂等）。
func (c *Client) RevokeModelPermission(ctx context.Context, id string) (*mock.ModelPermission, error) {
	var perm mock.ModelPermission
	body := map[string]string{"reason": "tenant_deactivation"}
	if err := c.post(ctx, fmt.Sprintf("/v1/model-permissions/%s/revoke", id), body, &perm); err != nil {
		return nil, err
	}
	return &perm, nil
}

// ListQueues 获取租户任务队列样例。
func (c *Client) ListQueues(ctx context.Context, tenantID string) ([]mock.TaskQueue, error) {
	var resp listResponse[mock.TaskQueue]
	if err := c.get(ctx, fmt.Sprintf("/v1/tenants/%s/queues", tenantID), &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// StopQueue 停止指定任务队列（幂等）。
func (c *Client) StopQueue(ctx context.Context, id string) (*mock.TaskQueue, error) {
	var queue mock.TaskQueue
	body := map[string]string{"reason": "tenant_deactivation"}
	if err := c.post(ctx, fmt.Sprintf("/v1/queues/%s/stop", id), body, &queue); err != nil {
		return nil, err
	}
	return &queue, nil
}

// Health 检查 mock 是否可达。
func (c *Client) Health(ctx context.Context) error {
	var dst map[string]any
	return c.get(ctx, "/healthz", &dst)
}

func (c *Client) get(ctx context.Context, path string, dst any) error {
	return c.do(ctx, http.MethodGet, path, nil, dst)
}

func (c *Client) post(ctx context.Context, path string, body any, dst any) error {
	return c.do(ctx, http.MethodPost, path, body, dst)
}

func (c *Client) do(ctx context.Context, method, path string, body any, dst any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("请求 mock %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &APIError{Method: method, Path: path, StatusCode: resp.StatusCode, Message: msg}
	}
	if dst != nil && len(data) > 0 {
		if err := json.Unmarshal(data, dst); err != nil {
			return fmt.Errorf("解析 mock 响应 %s: %w", path, err)
		}
	}
	return nil
}
