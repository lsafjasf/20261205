package review

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// RetryReasons 允许的重试原因，来自 JSON 配置文件。
type RetryReasons struct {
	Reasons []string `json:"reasons"`
}

// FixConfig 修复配置，存于 JSON 文件；MatchField/MatchValue 圈定受影响任务。
type FixConfig struct {
	ID          string      `json:"id"`
	FailureType FailureType `json:"failure_type"`
	MatchField  string      `json:"match_field"`
	MatchValue  string      `json:"match_value"`
	Note        string      `json:"note"`
	Applied     bool        `json:"applied"`
}

// LoadRetryReasons 从 JSON 文件读取重试原因。
func LoadRetryReasons(path string) (*RetryReasons, error) {
	var rr RetryReasons
	if err := loadJSON(path, &rr); err != nil {
		return nil, err
	}
	return &rr, nil
}

// LoadFixConfigs 从 JSON 文件读取修复配置。
func LoadFixConfigs(path string) ([]FixConfig, error) {
	var cfgs []FixConfig
	if err := loadJSON(path, &cfgs); err != nil {
		return nil, err
	}
	return cfgs, nil
}

func loadJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", path, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	return nil
}

// ApplyFix 应用修复配置，只重跑与该配置匹配的受影响任务。
func (q *Queue) ApplyFix(cfg FixConfig) ([]*ReviewItem, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var affected []*ReviewItem
	for _, item := range q.items {
		if item.FailureType != cfg.FailureType {
			continue
		}
		if item.Status == StatusClosed || item.Status == StatusRecovered {
			continue
		}
		if cfg.MatchField != "" {
			v, ok := item.Detail[cfg.MatchField]
			if !ok || fmt.Sprint(v) != cfg.MatchValue {
				continue
			}
		}
		item.Status = StatusRerunning
		item.UpdatedAt = time.Now()
		affected = append(affected, item)
	}
	if len(affected) == 0 {
		return nil, fmt.Errorf("修复配置 %s 未匹配到受影响任务", cfg.ID)
	}
	// 模拟重跑完成：受影响任务恢复。
	for _, item := range affected {
		item.Status = StatusRecovered
		item.UpdatedAt = time.Now()
	}
	return affected, nil
}
