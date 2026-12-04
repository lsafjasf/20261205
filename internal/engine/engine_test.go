package engine

import (
	"path/filepath"
	"testing"
	"time"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/mockdata"
	"entitlementsim/internal/store"
)

func testHarness(t *testing.T) (*Engine, *ApprovalService, *TaskService, *store.Store, time.Time) {
	t.Helper()
	cat, err := mockdata.Load()
	if err != nil {
		t.Fatalf("加载 mock 目录失败: %v", err)
	}
	st := store.New(filepath.Join(t.TempDir(), "data"))
	if err := st.Ensure(); err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return base }
	return New(st, cat, clock), NewApprovalService(st, cat, clock), NewTaskService(st, cat, clock), st, base
}

func seedAccount(t *testing.T, st *store.Store, planID string) domain.AccountState {
	t.Helper()
	cat, _ := mockdata.Load()
	plan, err := cat.Plan(planID)
	if err != nil {
		t.Fatalf("套餐不存在: %v", err)
	}
	account := domain.AccountState{
		AccountID: "acct-test",
		PlanID:    plan.ID,
		Status:    domain.AccountActive,
		Base:      plan.Entitlements(),
		Grants:    []domain.TempGrant{},
		Version:   1,
		UpdatedAt: time.Now(),
	}
	if err := st.SaveAccount(account); err != nil {
		t.Fatalf("保存账户失败: %v", err)
	}
	return account
}

func TestSimulateDoesNotTouchProduction(t *testing.T) {
	eng, _, _, st, _ := testHarness(t)
	seedAccount(t, st, "p-pro")
	before, _ := st.LoadAccount("acct-test")

	result, err := eng.Simulate(Request{
		AccountID:  "acct-test",
		Operation:  domain.OpUpgrade,
		TargetPlan: "p-ultra",
	})
	if err != nil {
		t.Fatalf("升级模拟失败: %v", err)
	}
	if result.ProductionTouched {
		t.Fatal("模拟结果不应触碰生产权益")
	}
	if result.Status != domain.SimSimulated {
		t.Fatalf("新模拟状态应为 simulated，实际 %s", result.Status)
	}
	after, _ := st.LoadAccount("acct-test")
	if after.PlanID != before.PlanID || after.Version != before.Version {
		t.Fatalf("模拟修改了生产账户: before=%s/v%d after=%s/v%d",
			before.PlanID, before.Version, after.PlanID, after.Version)
	}
	if result.Diff.ContextAfter != 256000 || result.Diff.ConcurrencyAfter != 8 {
		t.Fatalf("升级投影错误: 上下文=%d 并发=%d", result.Diff.ContextAfter, result.Diff.ConcurrencyAfter)
	}
	if len(result.Diff.ModelsAdded) != 1 || result.Diff.ModelsAdded[0].ID != "m-ultra" {
		t.Fatalf("应新增 m-ultra，实际 %+v", result.Diff.ModelsAdded)
	}
}

func TestOperationDirectionValidation(t *testing.T) {
	eng, _, _, st, _ := testHarness(t)
	seedAccount(t, st, "p-pro")
	cases := []struct {
		name string
		req  Request
	}{
		{"升级到更低套餐", Request{AccountID: "acct-test", Operation: domain.OpUpgrade, TargetPlan: "p-free"}},
		{"降级到更高套餐", Request{AccountID: "acct-test", Operation: domain.OpDowngrade, TargetPlan: "p-ultra"}},
		{"同套餐变更", Request{AccountID: "acct-test", Operation: domain.OpUpgrade, TargetPlan: "p-pro"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := eng.Simulate(tc.req); err == nil {
				t.Fatal("期望校验失败但通过了")
			}
		})
	}
}

func TestDeactivateProjectsZero(t *testing.T) {
	eng, _, _, st, _ := testHarness(t)
	seedAccount(t, st, "p-pro")
	result, err := eng.Simulate(Request{AccountID: "acct-test", Operation: domain.OpDeactivate})
	if err != nil {
		t.Fatalf("停用模拟失败: %v", err)
	}
	if result.ProjectedStatus != domain.AccountDeactivated {
		t.Fatalf("投影状态应为 deactivated，实际 %s", result.ProjectedStatus)
	}
	if result.Projected.ContextWindow != 0 || result.Projected.Concurrency != 0 ||
		len(result.Projected.Models) != 0 || len(result.Projected.Tools) != 0 {
		t.Fatalf("停用投影应全部清零，实际 %+v", result.Projected)
	}
	account, _ := st.LoadAccount("acct-test")
	if account.Status != domain.AccountActive {
		t.Fatal("模拟阶段不得停用生产账户")
	}
}
