package hierarchy

import (
	"testing"

	"policyreview/internal/domain"
)

func sampleRules() []domain.Rule {
	return []domain.Rule{
		{ID: "p1", Scope: domain.Scope{Kind: domain.ScopePlatform, ID: "root"}, Resource: "r", Action: "a", Effect: domain.EffectDeny, Enabled: true},
		{ID: "t1", Scope: domain.Scope{Kind: domain.ScopeTenant, ID: "ten", ParentID: "root"}, Resource: "r", Action: "a", Effect: domain.EffectAllow, Enabled: true},
		{ID: "f1", Scope: domain.Scope{Kind: domain.ScopeFunction, ID: "fn", ParentID: "ten"}, Resource: "r", Action: "a", Effect: domain.EffectAllow, Enabled: true},
	}
}

func TestChainOrder(t *testing.T) {
	tree, err := New(sampleRules(), []domain.Task{
		{ID: "task-1", FunctionID: "fn"},
	})
	if err != nil {
		t.Fatalf("构建层级树失败: %v", err)
	}

	chain, err := tree.Chain(domain.ScopeTask, "task-1")
	if err != nil {
		t.Fatalf("获取祖先链失败: %v", err)
	}

	wantKinds := []domain.ScopeKind{domain.ScopeTask, domain.ScopeFunction, domain.ScopeTenant, domain.ScopePlatform}
	if len(chain) != len(wantKinds) {
		t.Fatalf("祖先链长度 = %d, 期望 %d", len(chain), len(wantKinds))
	}
	for i, kind := range wantKinds {
		if chain[i].Kind != kind {
			t.Fatalf("chain[%d].Kind = %s, 期望 %s", i, chain[i].Kind, kind)
		}
	}
}

func TestMissingParentRejected(t *testing.T) {
	bad := []domain.Rule{
		{ID: "x", Scope: domain.Scope{Kind: domain.ScopeTenant, ID: "ten", ParentID: "ghost"}, Enabled: true},
	}
	if _, err := New(bad, nil); err == nil {
		t.Fatal("缺失父节点时应返回错误")
	}
}
