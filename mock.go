package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// MockSource 本地 mock：从 JSON 文件读取内容分类样例，替代真实分类服务。
type MockSource struct {
	path string
}

func NewMockSource(path string) *MockSource {
	return &MockSource{path: path}
}

// Samples 读取全部分类样例。
func (m *MockSource) Samples() ([]ClassificationSample, error) {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return nil, fmt.Errorf("read mock samples: %w", err)
	}
	var samples []ClassificationSample
	if err := json.Unmarshal(data, &samples); err != nil {
		return nil, fmt.Errorf("parse mock samples: %w", err)
	}
	return samples, nil
}
