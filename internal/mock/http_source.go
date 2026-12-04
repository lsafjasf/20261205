package mock

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"policyreview/internal/domain"
)

func (h HTTPSource) client() *http.Client {
	if h.HTTPClient != nil {
		return h.HTTPClient
	}
	return http.DefaultClient
}

func (h HTTPSource) path(current bool) string {
	if current {
		if h.CurrentPath != "" {
			return h.CurrentPath
		}
		return PathCurrent
	}
	if h.ProposedPath != "" {
		return h.ProposedPath
	}
	return PathProposed
}

// LoadCurrent 从本地 mock 服务读取当前策略样本。
func (h HTTPSource) LoadCurrent() (*domain.Snapshot, error) {
	return h.fetch(h.path(true))
}

// LoadProposed 从本地 mock 服务读取拟议策略样本。
func (h HTTPSource) LoadProposed() (*domain.Snapshot, error) {
	return h.fetch(h.path(false))
}

func (h HTTPSource) fetch(path string) (*domain.Snapshot, error) {
	url := h.BaseURL + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 mock 请求失败: %w", err)
	}
	resp, err := h.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用本地 mock 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("mock 响应状态异常 %d: %s", resp.StatusCode, string(body))
	}

	var snapshot domain.Snapshot
	if err := json.NewDecoder(resp.Body).Decode(&snapshot); err != nil {
		return nil, fmt.Errorf("解析 mock 响应失败: %w", err)
	}
	return &snapshot, nil
}
