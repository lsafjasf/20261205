package review

import (
	"fmt"
)

// Suggestion 任务恢复建议，来自本地 mock 文件。
type Suggestion struct {
	FailureType FailureType `json:"failure_type"`
	MatchField  string      `json:"match_field,omitempty"`
	MatchValue  string      `json:"match_value,omitempty"`
	Advice      string      `json:"advice"`
}

// LoadSuggestions 从本地 mock JSON 读取恢复建议。
func LoadSuggestions(path string) ([]Suggestion, error) {
	var ss []Suggestion
	if err := loadJSON(path, &ss); err != nil {
		return nil, err
	}
	return ss, nil
}

// SuggestFor 为复核项挑选最匹配的恢复建议：精确匹配优先，其次按类型兜底。
func SuggestFor(item *ReviewItem, ss []Suggestion) (string, bool) {
	fallback := ""
	for _, s := range ss {
		if s.FailureType != item.FailureType {
			continue
		}
		if s.MatchField == "" {
			if fallback == "" {
				fallback = s.Advice
			}
			continue
		}
		if v, ok := item.Detail[s.MatchField]; ok && fmt.Sprint(v) == s.MatchValue {
			return s.Advice, true
		}
	}
	if fallback != "" {
		return fallback, true
	}
	return "", false
}
