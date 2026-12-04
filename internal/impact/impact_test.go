package impact

import (
	"testing"

	"policyreview/internal/domain"
	"policyreview/internal/hierarchy"
	"policyreview/internal/rules"
)

func TestRunningTaskPinnedToStartupPolicy(t *testing.T) {
	platform := domain.Scope{Kind: domain.ScopePlatform, ID: "root"}
	tenant := domain.Scope{Kind: domain.ScopeTenant, ID: "ten", ParentID: "root"}
	function := domain.Scope{Kind: domain.ScopeFunction, ID: "fn", ParentID: "ten"}

	base := &domain.Snapshot{
		PolicyID: "base",
		Rules: []domain.Rule{
			{ID: "p-allow", Scope: platform, Resource: "model:x", Action: "invoke", Effect: domain.EffectAllow, Enabled: true},
			{ID: "t-base", Scope: tenant, Resource: "model:t", Action: "invoke", Effect: domain.EffectAllow, Enabled: true},
			{ID: "f-deny", Scope: function, Resource: "model:y", Action: "invoke", Effect: domain.EffectDeny, Enabled: true},
		},
		Tasks: []domain.Task{
			{ID: "running-task", FunctionID: "fn", Running: true, StartupPolicyID: "base"},
			{ID: "stopped-task", FunctionID: "fn", Running: false, StartupPolicyID: "base"},
		},
	}
	proposed := &domain.Snapshot{
		PolicyID: "next",
		Rules: []domain.Rule{
			{ID: "p-allow", Scope: platform, Resource: "model:x", Action: "invoke", Effect: domain.EffectDeny, Enabled: true},
			{ID: "t-base", Scope: tenant, Resource: "model:t", Action: "invoke", Effect: domain.EffectAllow, Enabled: true},
			{ID: "f-deny", Scope: function, Resource: "model:y", Action: "invoke", Effect: domain.EffectDeny, Enabled: true},
			{ID: "f-new", Scope: function, Resource: "model:z", Action: "invoke", Effect: domain.EffectDeny, Enabled: true},
		},
		Tasks: base.Tasks,
	}

	tree, err := hierarchy.New(proposed.Rules, proposed.Tasks)
	if err != nil {
		t.Fatalf("层级树构建失败: %v", err)
	}
	proposedConflicts := rules.FindConflicts(tree, rules.BuildIndex(proposed.Rules))
	assessment, err := Evaluate(base, proposed, tree, proposedConflicts)
	if err != nil {
		t.Fatalf("影响评估失败: %v", err)
	}

	var running, stopped *ScopeImpact
	for i := range assessment.Tasks {
		switch assessment.Tasks[i].Scope.ID {
		case "running-task":
			running = &assessment.Tasks[i]
		case "stopped-task":
			stopped = &assessment.Tasks[i]
		}
	}

	if running == nil || stopped == nil {
		t.Fatalf("缺少任务评估结果: %+v", assessment.Tasks)
	}
	if !running.Pinned {
		t.Error("运行中任务必须固定在启动时策略，Pinned 应为 true")
	}
	if len(running.Added) != 0 || len(running.Removed) != 0 || len(running.Changed) != 0 {
		t.Errorf("固定策略的运行中任务不应计算策略变化: %+v", running)
	}
	if running.StartupPolicyID != "base" {
		t.Errorf("运行中任务应保留启动策略 ID, 得到 %q", running.StartupPolicyID)
	}
	if stopped.Pinned {
		t.Error("未运行任务不应被固定，下次启动应采用新策略")
	}
	if len(stopped.Added) == 0 {
		t.Error("未运行任务应能看到新增保护对象的影响")
	}
}
