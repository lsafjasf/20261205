// Package rules 实现安全策略规则的就近生效评估、冲突检测与变更差异计算。
package rules

import (
	"sort"

	"policyreview/internal/domain"
	"policyreview/internal/hierarchy"
)

// Index 按作用域与保护对象对启用规则建索引。
type Index struct {
	// byScope 的第二层以 RuleKey 映射规则；同一键若存在多条规则即为同域冲突。
	byScope map[string]map[domain.RuleKey][]domain.Rule
}

func scopeKey(scope domain.Scope) string {
	return string(scope.Kind) + ":" + scope.ID
}

// BuildIndex 仅收录启用状态的规则。
func BuildIndex(rules []domain.Rule) *Index {
	idx := &Index{byScope: make(map[string]map[domain.RuleKey][]domain.Rule)}
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		sk := scopeKey(rule.Scope)
		bucket, ok := idx.byScope[sk]
		if !ok {
			bucket = make(map[domain.RuleKey][]domain.Rule)
			idx.byScope[sk] = bucket
		}
		bucket[rule.Key()] = append(bucket[rule.Key()], rule)
	}
	return idx
}

// At 返回某作用域内某保护对象的全部启用规则（可能为同域冲突的多条）。
func (x *Index) At(scope domain.Scope, key domain.RuleKey) []domain.Rule {
	if bucket, ok := x.byScope[scopeKey(scope)]; ok {
		if rs, ok := bucket[key]; ok {
			return append([]domain.Rule(nil), rs...)
		}
	}
	return nil
}

// KeysAt 返回某作用域内出现过的全部保护对象键。
func (x *Index) KeysAt(scope domain.Scope) map[domain.RuleKey]bool {
	out := make(map[domain.RuleKey]bool)
	if bucket, ok := x.byScope[scopeKey(scope)]; ok {
		for key := range bucket {
			out[key] = true
		}
	}
	return out
}

// EffectiveRule 沿祖先链就近返回生效规则。
// 若最近的含规则作用域存在同域冲突，返回该组规则及 conflict=true。
func (x *Index) EffectiveRule(chain []domain.Scope, key domain.RuleKey) (rule *domain.Rule, conflictGroup []domain.Rule, conflict bool) {
	for _, scope := range chain {
		rs := x.At(scope, key)
		if len(rs) == 0 {
			continue
		}
		if len(rs) > 1 {
			return nil, rs, true
		}
		r := rs[0]
		return &r, nil, false
	}
	return nil, nil, false
}

// Conflict 描述一组相互冲突的规则。
type Conflict struct {
	Resource string        `json:"resource"`
	Action   string        `json:"action"`
	Scope    domain.Scope  `json:"scope"`
	Rules    []domain.Rule `json:"rules"`
	Kind     string        `json:"kind"`
	// PreExisting 表示该冲突在变更前的基线快照中已存在。
	PreExisting bool `json:"preExisting"`
}

const (
	ConflictSameScope = "same-scope"
	ConflictOverride  = "override"
)

// FindConflicts 检测同域冲突与跨层级覆盖冲突。
func FindConflicts(tree *hierarchy.Tree, idx *Index) []Conflict {
	conflicts := make([]Conflict, 0)

	// 同域冲突：同一作用域、同一保护对象存在多条效果不同的启用规则。
	for _, bucket := range idx.byScope {
		for key, rs := range bucket {
			if !mixedEffect(rs) {
				continue
			}
			conflicts = append(conflicts, Conflict{
				Resource: key.Resource,
				Action:   key.Action,
				Scope:    rs[0].Scope,
				Rules:    sortedRules(rs),
				Kind:     ConflictSameScope,
			})
		}
	}

	// 跨层级覆盖冲突：窄层规则覆盖了宽层的相反效果规则。
	for _, scope := range tree.Scopes() {
		chain, err := tree.Chain(scope.Kind, scope.ID)
		if err != nil {
			continue
		}
		if len(chain) < 2 {
			continue
		}
		narrow := chain[0]
		for key, rs := range idx.byScope[scopeKey(narrow)] {
			if mixedEffect(rs) {
				continue // 同域冲突已单独报告
			}
			narrowRule := rs[0]
			for _, ancestor := range chain[1:] {
				ancestorRules := idx.At(ancestor, key)
				if len(ancestorRules) == 0 || mixedEffect(ancestorRules) {
					continue
				}
				if ancestorRules[0].Effect != narrowRule.Effect {
					conflicts = append(conflicts, Conflict{
						Resource: key.Resource,
						Action:   key.Action,
						Scope:    narrow,
						Rules:    sortedRules(append([]domain.Rule{narrowRule}, ancestorRules...)),
						Kind:     ConflictOverride,
					})
					break
				}
			}
		}
	}

	sortConflicts(conflicts)
	return conflicts
}

func mixedEffect(rules []domain.Rule) bool {
	effects := make(map[string]bool)
	for _, rule := range rules {
		effects[rule.Effect] = true
	}
	return len(effects) > 1
}

func sortedRules(in []domain.Rule) []domain.Rule {
	out := append([]domain.Rule(nil), in...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func sortConflicts(in []Conflict) {
	sort.Slice(in, func(i, j int) bool {
		if in[i].Resource != in[j].Resource {
			return in[i].Resource < in[j].Resource
		}
		if in[i].Action != in[j].Action {
			return in[i].Action < in[j].Action
		}
		if in[i].Kind != in[j].Kind {
			return in[i].Kind < in[j].Kind
		}
		return scopeKey(in[i].Scope) < scopeKey(in[j].Scope)
	})
}
