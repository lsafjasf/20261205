package rules

import (
	"testing"

	"policyreview/internal/domain"
	"policyreview/internal/hierarchy"
)

func scope(kind domain.ScopeKind, id, parent string) domain.Scope {
	return domain.Scope{Kind: kind, ID: id, ParentID: parent}
}

func rule(id string, sc domain.Scope, resource, effect string, enabled bool) domain.Rule {
	return domain.Rule{
		ID: id, Scope: sc, Resource: resource, Action: "invoke",
		Effect: effect, Enabled: enabled,
	}
}

func TestEffectiveRuleNearestWins(t *testing.T) {
	platform := scope(domain.ScopePlatform, "root", "")
	tenant := scope(domain.ScopeTenant, "ten", "root")
	rules := []domain.Rule{
		rule("p-deny", platform, "model:x", domain.EffectDeny, true),
		rule("t-allow", tenant, "model:x", domain.EffectAllow, true),
	}
	tree, err := hierarchy.New(rules, nil)
	if err != nil {
		t.Fatalf("层级树构建失败: %v", err)
	}
	idx := BuildIndex(rules)
	chain, err := tree.Chain(domain.ScopeTenant, "ten")
	if err != nil {
		t.Fatalf("祖先链获取失败: %v", err)
	}

	got, group, conflict := idx.EffectiveRule(chain, domain.RuleKey{Resource: "model:x", Action: "invoke"})
	if conflict || group != nil {
		t.Fatal("就近生效不应判定为冲突")
	}
	if got == nil || got.ID != "t-allow" {
		t.Fatalf("期望租户层 t-allow 就近生效，得到 %+v", got)
	}

	rootChain, err := tree.Chain(domain.ScopePlatform, "root")
	if err != nil {
		t.Fatalf("平台祖先链获取失败: %v", err)
	}
	got, _, _ = idx.EffectiveRule(rootChain, domain.RuleKey{Resource: "model:x", Action: "invoke"})
	if got == nil || got.ID != "p-deny" {
		t.Fatalf("平台层应命中 p-deny，得到 %+v", got)
	}
}

func TestDisabledRuleIgnored(t *testing.T) {
	platform := scope(domain.ScopePlatform, "root", "")
	rules := []domain.Rule{
		rule("p-off", platform, "model:x", domain.EffectDeny, false),
	}
	idx := BuildIndex(rules)
	got, _, conflict := idx.EffectiveRule(
		[]domain.Scope{platform},
		domain.RuleKey{Resource: "model:x", Action: "invoke"},
	)
	if got != nil || conflict {
		t.Fatalf("停用规则不应参与评估，得到 %+v", got)
	}
}

func TestFindConflicts(t *testing.T) {
	platform := scope(domain.ScopePlatform, "root", "")
	tenant := scope(domain.ScopeTenant, "ten", "root")
	rules := []domain.Rule{
		rule("p-deny", platform, "model:x", domain.EffectDeny, true),
		rule("t-allow", tenant, "model:x", domain.EffectAllow, true),
		rule("t-deny", tenant, "model:y", domain.EffectDeny, true),
		rule("t-allow-y", tenant, "model:y", domain.EffectAllow, true),
	}
	tree, err := hierarchy.New(rules, nil)
	if err != nil {
		t.Fatalf("层级树构建失败: %v", err)
	}
	conflicts := FindConflicts(tree, BuildIndex(rules))

	var sawSameScope, sawOverride bool
	for _, conflict := range conflicts {
		if conflict.Kind == ConflictSameScope && conflict.Resource == "model:y" {
			sawSameScope = true
		}
		if conflict.Kind == ConflictOverride && conflict.Resource == "model:x" {
			sawOverride = true
		}
	}
	if !sawSameScope {
		t.Error("未检测到同域冲突 model:y")
	}
	if !sawOverride {
		t.Error("未检测到跨层级覆盖冲突 model:x")
	}
}
