// Package impact 沿平台、租户、功能、运行中任务四级层级计算策略变更的影响范围。
package impact

import (
	"sort"

	"policyreview/internal/domain"
	"policyreview/internal/hierarchy"
	"policyreview/internal/rules"
)

// EffectivePolicy 是某作用域内所有保护对象的就近生效结果。
type EffectivePolicy map[domain.RuleKey]EffectiveEntry

// EffectiveEntry 记录一个保护对象在某作用域的生效规则。
type EffectiveEntry struct {
	Rule          *domain.Rule  `json:"-"`
	Conflict      bool          `json:"conflict"`
	ConflictGroup []domain.Rule `json:"conflictGroup,omitempty"`
}

// ScopeImpact 是单个作用域节点的影响结论。
type ScopeImpact struct {
	Scope     domain.Scope     `json:"scope"`
	Added     []domain.RuleKey `json:"added"`
	Removed   []domain.RuleKey `json:"removed"`
	Changed   []ChangedEffect  `json:"changed"`
	Conflicts []rules.Conflict `json:"conflicts"`
	// Pinned 仅用于运行中任务：true 表示任务沿用启动时策略，本次不生效。
	Pinned bool `json:"pinned,omitempty"`
	// StartupPolicyID 记录运行中任务启动时固定的策略标识。
	StartupPolicyID string `json:"startupPolicyId,omitempty"`
}

// ChangedEffect 记录同一保护对象效果由 allow 变 deny 或反向变化。
type ChangedEffect struct {
	Key  domain.RuleKey `json:"key"`
	From string         `json:"from"`
	To   string         `json:"to"`
}

// Assessment 汇总全层级的影响范围。
type Assessment struct {
	Scopes []ScopeImpact `json:"scopes"`
	Tasks  []ScopeImpact `json:"tasks"`
}

// Evaluate 计算基线与拟议策略在每个作用域上的有效策略差异。
func Evaluate(base, proposed *domain.Snapshot, tree *hierarchy.Tree,
	proposedConflicts []rules.Conflict) (*Assessment, error) {

	baseIdx := rules.BuildIndex(base.Rules)
	proposedIdx := rules.BuildIndex(proposed.Rules)

	assessment := &Assessment{
		Scopes: make([]ScopeImpact, 0),
		Tasks:  make([]ScopeImpact, 0),
	}

	conflictsByScope := indexConflicts(proposedConflicts)

	for _, scope := range tree.Scopes() {
		if scope.Kind == domain.ScopeTask {
			continue // 运行中任务单独处理
		}
		chain, err := tree.Chain(scope.Kind, scope.ID)
		if err != nil {
			return nil, err
		}
		basePolicy := effectivePolicy(chain, baseIdx)
		proposedPolicy := effectivePolicy(chain, proposedIdx)

		impact := comparePolicy(scope, basePolicy, proposedPolicy)
		if scopeConflicts, ok := conflictsByScope[scopeKey(scope)]; ok {
			impact.Conflicts = scopeConflicts
		}
		assessment.Scopes = append(assessment.Scopes, impact)
	}

	for _, task := range proposed.Tasks {
		assessment.Tasks = append(assessment.Tasks, evaluateTask(task, tree, baseIdx, proposedIdx))
	}

	sort.Slice(assessment.Scopes, func(i, j int) bool {
		if assessment.Scopes[i].Scope.Kind != assessment.Scopes[j].Scope.Kind {
			return assessment.Scopes[i].Scope.Kind.Level() < assessment.Scopes[j].Scope.Kind.Level()
		}
		return assessment.Scopes[i].Scope.ID < assessment.Scopes[j].Scope.ID
	})
	sort.Slice(assessment.Tasks, func(i, j int) bool {
		return assessment.Tasks[i].Scope.ID < assessment.Tasks[j].Scope.ID
	})
	return assessment, nil
}

func evaluateTask(task domain.Task, tree *hierarchy.Tree,
	baseIdx, proposedIdx *rules.Index) ScopeImpact {

	scope := domain.Scope{Kind: domain.ScopeTask, ID: task.ID, ParentID: task.FunctionID}
	result := ScopeImpact{
		Scope:           scope,
		StartupPolicyID: task.StartupPolicyID,
		Added:           make([]domain.RuleKey, 0),
		Removed:         make([]domain.RuleKey, 0),
		Changed:         make([]ChangedEffect, 0),
		Conflicts:       make([]rules.Conflict, 0),
	}

	// 运行中任务保持启动时策略：仅当任务停止后重启才会采用新策略。
	if task.Running {
		result.Pinned = true
		return result
	}

	chain, err := tree.Chain(domain.ScopeTask, task.ID)
	if err != nil {
		return result
	}
	basePolicy := effectivePolicy(chain, baseIdx)
	proposedPolicy := effectivePolicy(chain, proposedIdx)
	impact := comparePolicy(scope, basePolicy, proposedPolicy)
	impact.StartupPolicyID = task.StartupPolicyID
	return impact
}

func effectivePolicy(chain []domain.Scope, idx *rules.Index) EffectivePolicy {
	keys := collectKeys(chain, idx)
	out := make(EffectivePolicy, len(keys))
	for key := range keys {
		rule, group, conflict := idx.EffectiveRule(chain, key)
		entry := EffectiveEntry{Rule: rule, Conflict: conflict, ConflictGroup: group}
		out[key] = entry
	}
	return out
}

func collectKeys(chain []domain.Scope, idx *rules.Index) map[domain.RuleKey]bool {
	keys := make(map[domain.RuleKey]bool)
	for _, scope := range chain {
		for key := range idx.KeysAt(scope) {
			keys[key] = true
		}
	}
	return keys
}

func comparePolicy(scope domain.Scope, base, proposed EffectivePolicy) ScopeImpact {
	impact := ScopeImpact{
		Scope:     scope,
		Added:     make([]domain.RuleKey, 0),
		Removed:   make([]domain.RuleKey, 0),
		Changed:   make([]ChangedEffect, 0),
		Conflicts: make([]rules.Conflict, 0),
	}
	for key, next := range proposed {
		prev, ok := base[key]
		switch {
		case !ok && next.Rule != nil:
			impact.Added = append(impact.Added, key)
		case ok && prev.Rule == nil && next.Rule != nil:
			impact.Added = append(impact.Added, key)
		case ok && prev.Rule != nil && next.Rule == nil:
			impact.Removed = append(impact.Removed, key)
		case ok && prev.Rule != nil && next.Rule != nil && prev.Rule.Effect != next.Rule.Effect:
			impact.Changed = append(impact.Changed, ChangedEffect{
				Key:  key,
				From: prev.Rule.Effect,
				To:   next.Rule.Effect,
			})
		}
	}
	for key, prev := range base {
		if _, ok := proposed[key]; !ok && prev.Rule != nil {
			impact.Removed = append(impact.Removed, key)
		}
	}
	sortKeys(impact.Added)
	sortKeys(impact.Removed)
	sort.Slice(impact.Changed, func(i, j int) bool {
		if impact.Changed[i].Key.Resource != impact.Changed[j].Key.Resource {
			return impact.Changed[i].Key.Resource < impact.Changed[j].Key.Resource
		}
		return impact.Changed[i].Key.Action < impact.Changed[j].Key.Action
	})
	return impact
}

func indexConflicts(conflicts []rules.Conflict) map[string][]rules.Conflict {
	out := make(map[string][]rules.Conflict)
	for _, conflict := range conflicts {
		sk := scopeKey(conflict.Scope)
		out[sk] = append(out[sk], conflict)
	}
	return out
}

func scopeKey(scope domain.Scope) string {
	return string(scope.Kind) + ":" + scope.ID
}

func sortKeys(keys []domain.RuleKey) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Resource != keys[j].Resource {
			return keys[i].Resource < keys[j].Resource
		}
		return keys[i].Action < keys[j].Action
	})
}
