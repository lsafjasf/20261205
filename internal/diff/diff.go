// Package diff 对比基线与拟议两份策略快照，产出新增、失效与冲突规则。
package diff

import (
	"sort"

	"policyreview/internal/domain"
	"policyreview/internal/hierarchy"
	"policyreview/internal/rules"
)

// ChangeKind 标识单条规则的变更类型。
type ChangeKind string

const (
	KindAdded      ChangeKind = "added"
	KindInvalid    ChangeKind = "invalidated"
	KindConflicted ChangeKind = "conflicted"
)

// RuleChange 描述一条规则在变更中的去向。
type RuleChange struct {
	Kind   ChangeKind  `json:"kind"`
	Rule   domain.Rule `json:"rule"`
	Reason string      `json:"reason"`
}

// Report 是一次策略变更影响评审的规则级结论。
type Report struct {
	Added       []RuleChange     `json:"added"`
	Invalidated []RuleChange     `json:"invalidated"`
	Conflicted  []rules.Conflict `json:"conflicted"`
}

const (
	reasonNewRule  = "拟议快照中出现的新规则"
	reasonRemoved  = "规则在拟议快照中被删除"
	reasonDisabled = "规则在拟议快照中被停用"
)

// Compute 生成规则级差异报告。
func Compute(base, proposed *domain.Snapshot) (*Report, error) {
	baseRules := indexByID(base.Rules)
	proposedRules := indexByID(proposed.Rules)

	report := &Report{
		Added:       make([]RuleChange, 0),
		Invalidated: make([]RuleChange, 0),
		Conflicted:  make([]rules.Conflict, 0),
	}

	// 新增规则：拟议有、基线无。
	for id, rule := range proposedRules {
		if _, existed := baseRules[id]; !existed && rule.Enabled {
			report.Added = append(report.Added, RuleChange{
				Kind:   KindAdded,
				Rule:   rule,
				Reason: reasonNewRule,
			})
		}
	}

	// 失效规则：被删除或被停用。
	for id, rule := range baseRules {
		next, kept := proposedRules[id]
		switch {
		case !kept:
			report.Invalidated = append(report.Invalidated, RuleChange{
				Kind:   KindInvalid,
				Rule:   rule,
				Reason: reasonRemoved,
			})
		case rule.Enabled && !next.Enabled:
			report.Invalidated = append(report.Invalidated, RuleChange{
				Kind:   KindInvalid,
				Rule:   next,
				Reason: reasonDisabled,
			})
		}
	}

	// 冲突规则：对比两份快照的冲突集合，标记既有冲突与新增冲突。
	baseTree, err := hierarchy.New(base.Rules, base.Tasks)
	if err != nil {
		return nil, err
	}
	proposedTree, err := hierarchy.New(proposed.Rules, proposed.Tasks)
	if err != nil {
		return nil, err
	}
	baseConflicts := rules.FindConflicts(baseTree, rules.BuildIndex(base.Rules))
	proposedConflicts := rules.FindConflicts(proposedTree, rules.BuildIndex(proposed.Rules))

	baseConflictKeys := make(map[string]bool, len(baseConflicts))
	for _, conflict := range baseConflicts {
		baseConflictKeys[conflictKey(conflict)] = true
	}
	for _, conflict := range proposedConflicts {
		conflict.PreExisting = baseConflictKeys[conflictKey(conflict)]
		report.Conflicted = append(report.Conflicted, conflict)
	}

	sortChanges(report.Added)
	sortChanges(report.Invalidated)
	return report, nil
}

func indexByID(rules []domain.Rule) map[string]domain.Rule {
	out := make(map[string]domain.Rule, len(rules))
	for _, rule := range rules {
		out[rule.ID] = rule
	}
	return out
}

func conflictKey(conflict rules.Conflict) string {
	return conflict.Kind + "|" + string(conflict.Scope.Kind) + "|" +
		conflict.Scope.ID + "|" + conflict.Resource + "|" + conflict.Action
}

func sortChanges(in []RuleChange) {
	sort.Slice(in, func(i, j int) bool { return in[i].Rule.ID < in[j].Rule.ID })
}
