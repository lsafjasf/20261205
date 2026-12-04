package main

import (
	"fmt"
	"slices"
	"strings"
)

// Analyzer 把误报工单分流到三类：真实违规、上下文误解、规则冲突。
// 三类结论互斥，优先级：真实违规 > 规则冲突 > 上下文误解。
type Analyzer struct {
	rules map[string]Rule
}

func NewAnalyzer(rules []Rule) *Analyzer {
	a := &Analyzer{rules: make(map[string]Rule, len(rules))}
	for _, r := range rules {
		a.rules[r.ID] = r
	}
	return a
}

// Classify 判定单条样例的误报分类。
func (a *Analyzer) Classify(s ClassificationSample) (Category, string) {
	// 1. 真实违规：模型判定与人工标注一致，维持处置。
	if slices.Contains(s.Labels, s.Predicted) {
		return CategoryRealViolation,
			fmt.Sprintf("模型判定 %q 与人工标注一致，属真实违规", s.Predicted)
	}
	// 2. 规则冲突：命中的多条规则动作相互矛盾。
	if conflict := a.conflictingRules(s.HitRules); conflict != "" {
		return CategoryRuleConflict, conflict
	}
	// 3. 上下文误解：其余误判默认归为缺少上下文。
	return CategoryContextMisunderstanding,
		fmt.Sprintf("模型判定 %q 但人工标注为 %s，疑似缺少上下文导致误判",
			s.Predicted, strings.Join(s.Labels, ","))
}

// conflictingRules 检查命中规则中是否存在动作矛盾（block 与 allow 并存）。
func (a *Analyzer) conflictingRules(hitIDs []string) string {
	actions := map[string][]string{}
	for _, id := range hitIDs {
		r, ok := a.rules[id]
		if !ok || !r.Enabled {
			continue
		}
		actions[r.Action] = append(actions[r.Action], id)
	}
	_, blocked := actions["block"]
	_, allowed := actions["allow"]
	if blocked && allowed {
		return fmt.Sprintf("规则 %s 要求拦截而规则 %s 要求放行，存在规则冲突",
			strings.Join(actions["block"], ","), strings.Join(actions["allow"], ","))
	}
	return ""
}
