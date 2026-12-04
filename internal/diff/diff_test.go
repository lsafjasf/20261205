package diff

import (
	"testing"

	"policyreview/internal/domain"
)

func sc(kind domain.ScopeKind, id string) domain.Scope {
	return domain.Scope{Kind: kind, ID: id}
}

func TestComputeAddedInvalidated(t *testing.T) {
	base := &domain.Snapshot{
		PolicyID: "base",
		Rules: []domain.Rule{
			{ID: "keep", Scope: sc(domain.ScopePlatform, "root"), Resource: "r1", Action: "a", Effect: domain.EffectAllow, Enabled: true},
			{ID: "gone", Scope: sc(domain.ScopePlatform, "root"), Resource: "r2", Action: "a", Effect: domain.EffectDeny, Enabled: true},
			{ID: "off", Scope: sc(domain.ScopePlatform, "root"), Resource: "r3", Action: "a", Effect: domain.EffectAllow, Enabled: true},
		},
	}
	proposed := &domain.Snapshot{
		PolicyID: "next",
		Rules: []domain.Rule{
			{ID: "keep", Scope: sc(domain.ScopePlatform, "root"), Resource: "r1", Action: "a", Effect: domain.EffectAllow, Enabled: true},
			{ID: "off", Scope: sc(domain.ScopePlatform, "root"), Resource: "r3", Action: "a", Effect: domain.EffectAllow, Enabled: false},
			{ID: "fresh", Scope: sc(domain.ScopePlatform, "root"), Resource: "r4", Action: "a", Effect: domain.EffectDeny, Enabled: true},
		},
	}

	report, err := Compute(base, proposed)
	if err != nil {
		t.Fatalf("差异计算失败: %v", err)
	}

	if len(report.Added) != 1 || report.Added[0].Rule.ID != "fresh" {
		t.Fatalf("新增规则不符合预期: %+v", report.Added)
	}

	invalidIDs := map[string]string{}
	for _, change := range report.Invalidated {
		invalidIDs[change.Rule.ID] = change.Reason
	}
	if len(invalidIDs) != 2 {
		t.Fatalf("失效规则数量 = %d, 期望 2: %+v", len(invalidIDs), invalidIDs)
	}
	if invalidIDs["gone"] != reasonRemoved {
		t.Errorf("gone 应为删除失效，实际 %q", invalidIDs["gone"])
	}
	if invalidIDs["off"] != reasonDisabled {
		t.Errorf("off 应为停用失效，实际 %q", invalidIDs["off"])
	}
}

func TestConflictMarkedPreExisting(t *testing.T) {
	platform := sc(domain.ScopePlatform, "root")
	conflicting := []domain.Rule{
		{ID: "allow-1", Scope: platform, Resource: "r", Action: "a", Effect: domain.EffectAllow, Enabled: true},
		{ID: "deny-1", Scope: platform, Resource: "r", Action: "a", Effect: domain.EffectDeny, Enabled: true},
	}
	base := &domain.Snapshot{PolicyID: "base", Rules: conflicting}
	proposed := &domain.Snapshot{PolicyID: "next", Rules: conflicting}

	report, err := Compute(base, proposed)
	if err != nil {
		t.Fatalf("差异计算失败: %v", err)
	}
	if len(report.Conflicted) != 1 {
		t.Fatalf("冲突数量 = %d, 期望 1", len(report.Conflicted))
	}
	if !report.Conflicted[0].PreExisting {
		t.Error("两份快照都存在的冲突应标记为既有冲突")
	}
}
