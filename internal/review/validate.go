package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ValidateNotification 使用 Go 标准库按失败类型校验通知。
func ValidateNotification(n *Notification) error {
	if strings.TrimSpace(n.TaskID) == "" {
		return errors.New("task_id 不能为空")
	}
	if n.Detail == nil {
		n.Detail = map[string]any{}
	}
	switch n.FailureType {
	case FailureStructureError:
		return validateStructureError(n.Detail)
	case FailureToolFailure:
		return validateToolFailure(n.Detail)
	case FailureContentBlocked:
		return validateContentBlocked(n.Detail)
	case FailureTimeout:
		return validateTimeout(n.Detail)
	default:
		return fmt.Errorf("未知失败类型: %q", n.FailureType)
	}
}

func requireString(d map[string]any, key string) (string, error) {
	v, ok := d[key]
	if !ok {
		return "", fmt.Errorf("缺少字段 %q", key)
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("字段 %q 必须为非空字符串", key)
	}
	return s, nil
}

func requireNumber(d map[string]any, key string) (float64, error) {
	v, ok := d[key]
	if !ok {
		return 0, fmt.Errorf("缺少字段 %q", key)
	}
	f, ok := v.(float64)
	if !ok {
		return 0, fmt.Errorf("字段 %q 必须为数字", key)
	}
	return f, nil
}

// validateStructureError 结构错误：需指明出错字段；若附带原始输出，必须是合法 JSON。
func validateStructureError(d map[string]any) error {
	if _, err := requireString(d, "field"); err != nil {
		return err
	}
	if raw, ok := d["raw_output"]; ok {
		s, ok := raw.(string)
		if !ok {
			return errors.New("字段 \"raw_output\" 必须为字符串")
		}
		var js any
		if err := json.Unmarshal([]byte(s), &js); err != nil {
			return fmt.Errorf("raw_output 不是合法 JSON: %w", err)
		}
	}
	return nil
}

// validateToolFailure 工具失败：需工具名与错误信息，退出码须为数字。
func validateToolFailure(d map[string]any) error {
	if _, err := requireString(d, "tool"); err != nil {
		return err
	}
	if _, err := requireString(d, "error"); err != nil {
		return err
	}
	if code, ok := d["exit_code"]; ok {
		if _, ok := code.(float64); !ok {
			return errors.New("字段 \"exit_code\" 必须为数字")
		}
	}
	return nil
}

// validateContentBlocked 内容拦截：需命中策略与类别。
func validateContentBlocked(d map[string]any) error {
	if _, err := requireString(d, "policy"); err != nil {
		return err
	}
	if _, err := requireString(d, "category"); err != nil {
		return err
	}
	return nil
}

// validateTimeout 超时：需超时阈值与耗时，且耗时达到阈值。
func validateTimeout(d map[string]any) error {
	limit, err := requireNumber(d, "timeout_ms")
	if err != nil {
		return err
	}
	if limit <= 0 {
		return errors.New("字段 \"timeout_ms\" 必须大于 0")
	}
	elapsed, err := requireNumber(d, "elapsed_ms")
	if err != nil {
		return err
	}
	if elapsed < limit {
		return fmt.Errorf("elapsed_ms(%v) 未达到 timeout_ms(%v)，不构成超时", elapsed, limit)
	}
	return nil
}

// classify 按失败类型推导风险与可恢复性。
func classify(n *Notification) (Risk, Recoverability) {
	switch n.FailureType {
	case FailureContentBlocked:
		return RiskHigh, RecoverManual
	case FailureToolFailure:
		return RiskMedium, RecoverConfig
	case FailureTimeout:
		return RiskMedium, RecoverAuto
	case FailureStructureError:
		return RiskLow, RecoverConfig
	default:
		return RiskLow, RecoverManual
	}
}
