// Package anomaly 提供来自本地 mock 的异常关联。
//
// 规则文件通过 go:embed 内嵌，不访问任何外部服务。规则中的指标为
// 原始敏感值，载入时经与事件库相同的 Masker 脱敏，因此匹配可以在
// 脱敏令牌层面进行，既不接触明文，又能保持关联关系。
package anomaly

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"secfeed/internal/mask"
	"secfeed/internal/model"
)

//go:embed mockdata/rules.json
var mockFS embed.FS

// Match 描述一次异常命中。
type Match struct {
	Anomaly  model.Anomaly `json:"anomaly"`
	EventIDs []string      `json:"event_ids"`
	Tokens   []string      `json:"tokens"`
}

// Engine 是本地 mock 异常关联引擎。
type Engine struct {
	rules []model.Anomaly
}

// Load 读取内嵌 mock 规则，并将指标脱敏为令牌。
func Load(m *mask.Masker) (*Engine, error) {
	raw, err := mockFS.ReadFile("mockdata/rules.json")
	if err != nil {
		return nil, fmt.Errorf("anomaly: 读取 mock 规则失败: %w", err)
	}
	var rules []model.Anomaly
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, fmt.Errorf("anomaly: 解析 mock 规则失败: %w", err)
	}
	for i := range rules {
		masked := make([]string, 0, len(rules[i].Indicators))
		for _, indicator := range rules[i].Indicators {
			masked = append(masked, m.MaskContent(indicator))
		}
		rules[i].Indicators = masked
	}
	return &Engine{rules: rules}, nil
}

// Rules 返回全部 mock 规则（指标已脱敏）。
func (e *Engine) Rules() []model.Anomaly {
	out := make([]model.Anomaly, len(e.rules))
	copy(out, e.rules)
	return out
}

// MatchCorrelation 针对单个事件关联 ID 计算异常命中。
// 仅在脱敏令牌上比对：事件载荷文本中出现规则令牌即视为命中。
func (e *Engine) MatchCorrelation(correlationID string, events []model.Event) []Match {
	var matches []Match
	for _, rule := range e.rules {
		if rule.CorrelationID != correlationID {
			continue
		}
		hitEvents := map[string]bool{}
		hitTokens := map[string]bool{}
		for _, ev := range events {
			if ev.CorrelationID != correlationID || ev.Status != model.StatusActive {
				continue
			}
			flat := flattenPayload(ev.Payload)
			for _, token := range rule.Indicators {
				if strings.Contains(flat, token) {
					hitEvents[ev.EventID] = true
					hitTokens[token] = true
				}
			}
		}
		if len(hitEvents) == 0 {
			continue
		}
		matches = append(matches, Match{
			Anomaly:  rule,
			EventIDs: sortedKeys(hitEvents),
			Tokens:   sortedKeys(hitTokens),
		})
	}
	return matches
}

// flattenPayload 将事件载荷序列化为单一字符串用于令牌包含匹配。
func flattenPayload(payload map[string]any) string {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(raw)
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	// 简单插入排序，避免引入额外依赖且集合通常很小。
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j-1] > keys[j]; j-- {
			keys[j-1], keys[j] = keys[j], keys[j-1]
		}
	}
	return keys
}
