// Package mock 提供固定样本的本地模拟响应。
// 批准前的模拟只能读取本地固定样本，不得访问真实策略服务。
package mock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"

	"policyreview/internal/domain"
)

// 固定样本在模拟服务上的访问路径。
const (
	PathCurrent  = "/mock/policies/current"
	PathProposed = "/mock/policies/proposed"
)

// Source 是策略快照的模拟来源。
type Source interface {
	LoadCurrent() (*domain.Snapshot, error)
	LoadProposed() (*domain.Snapshot, error)
}

// FileSource 从本地 JSON 文件读取固定样本。
type FileSource struct {
	CurrentPath  string
	ProposedPath string
}

func (f FileSource) LoadCurrent() (*domain.Snapshot, error) {
	return loadFile(f.CurrentPath)
}

func (f FileSource) LoadProposed() (*domain.Snapshot, error) {
	return loadFile(f.ProposedPath)
}

func loadFile(path string) (*domain.Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取固定样本失败 %s: %w", path, err)
	}
	var snapshot domain.Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, fmt.Errorf("解析固定样本失败 %s: %w", path, err)
	}
	return &snapshot, nil
}

// NewServer 启动一个返回本地固定样本的 httptest 服务。
// 返回的服务器由调用方通过 Close 关闭。
func NewServer(currentPath, proposedPath string) (*httptest.Server, error) {
	currentBytes, err := os.ReadFile(currentPath)
	if err != nil {
		return nil, fmt.Errorf("读取当前样本失败: %w", err)
	}
	proposedBytes, err := os.ReadFile(proposedPath)
	if err != nil {
		return nil, fmt.Errorf("读取拟议样本失败: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc(PathCurrent, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, currentBytes)
	})
	mux.HandleFunc(PathProposed, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, proposedBytes)
	})
	return httptest.NewServer(mux), nil
}

func writeJSON(w http.ResponseWriter, payload []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

// HTTPSource 通过本地 mock 服务的固定 URL 拉取样本。
type HTTPSource struct {
	BaseURL      string
	HTTPClient   *http.Client
	CurrentPath  string
	ProposedPath string
}
