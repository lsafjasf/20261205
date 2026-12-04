// Package mock provides fully local, deterministic stand-ins for the
// data, model and action capabilities described by the demo catalog.
// Nothing in this package performs network I/O or touches real user
// data; every fixture is compiled into the binary.
package mock

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Result is what a capability invocation returns to the caller.
type Result struct {
	TargetID string         `json:"targetId"`
	Kind     string         `json:"kind"`
	Summary  string         `json:"summary"`
	Output   map[string]any `json:"output"`
}

// Fixtures are the only "user data" the mock layer can see.
var fixtures = map[string]map[string]any{
	"data.contacts": {
		"contacts": []map[string]string{
			{"name": "林小北", "city": "杭州", "note": "mock 联系人 A"},
			{"name": "周闻", "city": "苏州", "note": "mock 联系人 B"},
			{"name": "许愿", "city": "上海", "note": "mock 联系人 C"},
		},
		"count": 3,
	},
	"data.notes": {
		"notes": []string{
			"这是第一条内置 mock 笔记，记录季度复盘安排。",
			"第二条 mock 笔记：准备演示环境，确认无网络依赖。",
			"第三条 mock 笔记：授权撤销后新请求应立即被拒绝。",
		},
		"count": 3,
	},
	"data.weather": {
		"city":         "示例市",
		"temperatures": []int{12, 14, 13, 16, 18, 17, 19},
		"unit":         "celsius",
	},
}

// ReadData returns a built-in fixture for a data target id.
func ReadData(targetID string) (Result, error) {
	data, ok := fixtures[targetID]
	if !ok {
		return Result{}, fmt.Errorf("mock: no data fixture for %q", targetID)
	}
	return Result{
		TargetID: targetID,
		Kind:     "data",
		Summary:  fmt.Sprintf("本地 mock 数据 %s，共 %d 个字段", targetID, len(data)),
		Output:   data,
	}, nil
}

// RunModel simulates a model call with deterministic, local rules.
func RunModel(targetID, input string) (Result, error) {
	switch targetID {
	case "model.summary":
		summary := summarize(input)
		return Result{
			TargetID: targetID,
			Kind:     "model",
			Summary:  "mock 摘要：" + summary,
			Output: map[string]any{
				"inputLength": len([]rune(input)),
				"headline":    summary,
				"engine":      "local-mock-summarizer",
			},
		}, nil
	case "model.sentiment":
		label, score := sentiment(input)
		return Result{
			TargetID: targetID,
			Kind:     "model",
			Summary:  "mock 情感分析：" + label,
			Output: map[string]any{
				"label":  label,
				"score":  score,
				"engine": "local-mock-sentiment",
			},
		}, nil
	case "model.forecast":
		prediction := forecast(input)
		return Result{
			TargetID: targetID,
			Kind:     "model",
			Summary:  fmt.Sprintf("mock 趋势预测：下一期约为 %.1f", prediction),
			Output: map[string]any{
				"nextValue": prediction,
				"engine":    "local-mock-forecast",
			},
		}, nil
	default:
		return Result{}, fmt.Errorf("mock: no model handler for %q", targetID)
	}
}

// RunAction simulates an irreversible, local side effect. The work
// directory confines any files the action creates or removes.
func RunAction(targetID, workDir string, now time.Time) (Result, error) {
	switch targetID {
	case "action.export":
		name := fmt.Sprintf("report-%s.txt", now.UTC().Format("20060102T150405.000000000"))
		path := filepath.Join(workDir, name)
		content := "mock 导出报告\n生成时间: " + now.UTC().Format(time.RFC3339Nano) +
			"\n说明: 本文件由本地 mock 动作写入，程序不会自动删除。\n"
		if err := os.MkdirAll(workDir, 0o755); err != nil {
			return Result{}, fmt.Errorf("mock: create work dir: %w", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return Result{}, fmt.Errorf("mock: write report: %w", err)
		}
		return Result{
			TargetID: targetID,
			Kind:     "action",
			Summary:  "已写入不可逆导出文件 " + name,
			Output:   map[string]any{"file": name, "path": path},
		}, nil
	case "action.purge":
		entries, err := os.ReadDir(workDir)
		if err != nil {
			if os.IsNotExist(err) {
				return Result{
					TargetID: targetID,
					Kind:     "action",
					Summary:  "工作区不存在，没有可清空的内容",
					Output:   map[string]any{"removed": 0},
				}, nil
			}
			return Result{}, fmt.Errorf("mock: read work dir: %w", err)
		}
		removed := 0
		for _, entry := range entries {
			if err := os.RemoveAll(filepath.Join(workDir, entry.Name())); err != nil {
				return Result{}, fmt.Errorf("mock: purge %s: %w", entry.Name(), err)
			}
			removed++
		}
		return Result{
			TargetID: targetID,
			Kind:     "action",
			Summary:  fmt.Sprintf("已不可逆清空工作区，删除 %d 项", removed),
			Output:   map[string]any{"removed": removed},
		}, nil
	default:
		return Result{}, fmt.Errorf("mock: no action handler for %q", targetID)
	}
}

func summarize(input string) string {
	text := strings.TrimSpace(input)
	runes := []rune(text)
	if len(runes) == 0 {
		return "空输入，没有可摘要内容"
	}
	limit := 24
	if len(runes) < limit {
		limit = len(runes)
	}
	return string(runes[:limit]) + "…"
}

func sentiment(input string) (string, float64) {
	positive := []string{"好", "满意", "顺利", "喜欢", "优秀", "稳定"}
	negative := []string{"差", "失望", "故障", "讨厌", "糟糕", "延迟"}
	score := 0.0
	for _, word := range positive {
		score += float64(strings.Count(input, word))
	}
	for _, word := range negative {
		score -= float64(strings.Count(input, word))
	}
	switch {
	case score > 0:
		return "正面", score
	case score < 0:
		return "负面", score
	default:
		return "中性", 0
	}
}

func forecast(input string) float64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(input))
	base := float64(hash.Sum64()%40) + 10
	return base
}
