// Package render 将评审结论呈现为文本评审页与 HTML 评审页。
package render

import (
	"fmt"
	"io"
	"strings"

	"policyreview/internal/diff"
	"policyreview/internal/domain"
	"policyreview/internal/impact"
	"policyreview/internal/review"
	"policyreview/internal/rules"
)

// Text 将评审结论以人类可读的文本评审页写入 w。
func Text(w io.Writer, result *review.Result) error {
	var b strings.Builder
	b.WriteString("AI 安全策略变更影响评审页\n")
	b.WriteString("==========================\n")
	fmt.Fprintf(&b, "基线策略: %s\n", result.BasePolicyID)
	fmt.Fprintf(&b, "拟议策略: %s\n\n", result.ProposedPolicyID)

	renderRuleChanges(&b, "新增规则", result.Report.Added)
	renderRuleChanges(&b, "失效规则", result.Report.Invalidated)
	renderConflicts(&b, result.Report.Conflicted)
	renderScopeImpacts(&b, result.Assessment.Scopes)
	renderTaskImpacts(&b, result.Assessment.Tasks)

	_, err := io.WriteString(w, b.String())
	return err
}

func renderRuleChanges(b *strings.Builder, title string, changes []diff.RuleChange) {
	fmt.Fprintf(b, "[%s] 共 %d 条\n", title, len(changes))
	if len(changes) == 0 {
		b.WriteString("  （无）\n\n")
		return
	}
	for _, change := range changes {
		fmt.Fprintf(b, "  - %s  %s/%s  effect=%s  scope=%s/%s  原因: %s\n",
			change.Rule.ID,
			change.Rule.Resource,
			change.Rule.Action,
			change.Rule.Effect,
			change.Rule.Scope.Kind,
			change.Rule.Scope.ID,
			change.Reason,
		)
	}
	b.WriteString("\n")
}

func renderConflicts(b *strings.Builder, conflicts []rules.Conflict) {
	fmt.Fprintf(b, "[冲突规则] 共 %d 组\n", len(conflicts))
	if len(conflicts) == 0 {
		b.WriteString("  （无）\n\n")
		return
	}
	for _, conflict := range conflicts {
		state := "新增冲突"
		if conflict.PreExisting {
			state = "既有冲突"
		}
		fmt.Fprintf(b, "  - %s/%s @ %s/%s  类型=%s  状态=%s  规则: %s\n",
			conflict.Resource,
			conflict.Action,
			conflict.Scope.Kind,
			conflict.Scope.ID,
			conflict.Kind,
			state,
			joinRuleIDs(conflict.Rules),
		)
	}
	b.WriteString("\n")
}

func renderScopeImpacts(b *strings.Builder, scopes []impact.ScopeImpact) {
	b.WriteString("[层级影响范围]\n")
	for _, scope := range scopes {
		fmt.Fprintf(b, "  %s/%s: 新增 %d, 失效 %d, 效果变化 %d, 冲突 %d\n",
			scope.Scope.Kind,
			scope.Scope.ID,
			len(scope.Added),
			len(scope.Removed),
			len(scope.Changed),
			len(scope.Conflicts),
		)
		for _, changed := range scope.Changed {
			fmt.Fprintf(b, "      变化 %s/%s: %s -> %s\n",
				changed.Key.Resource, changed.Key.Action, changed.From, changed.To)
		}
	}
	b.WriteString("\n")
}

func renderTaskImpacts(b *strings.Builder, tasks []impact.ScopeImpact) {
	b.WriteString("[运行中任务]\n")
	for _, task := range tasks {
		if task.Pinned {
			fmt.Fprintf(b, "  task/%s: 运行中，保持启动时策略 %s，本次变更不生效（重启后才采用新策略）\n",
				task.Scope.ID, task.StartupPolicyID)
			continue
		}
		fmt.Fprintf(b, "  task/%s: 未运行，下次启动将应用新策略（新增 %d, 失效 %d, 变化 %d）\n",
			task.Scope.ID, len(task.Added), len(task.Removed), len(task.Changed))
	}
	b.WriteString("\n")
}

func joinRuleIDs(rules []domain.Rule) string {
	ids := make([]string, 0, len(rules))
	for _, rule := range rules {
		ids = append(ids, rule.ID)
	}
	return strings.Join(ids, ", ")
}
