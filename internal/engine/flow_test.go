package engine

import (
	"strings"
	"testing"
	"time"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/mockdata"
	"entitlementsim/internal/report"
)

func mockLoadCatalog() (domain.Catalog, error) {
	return mockdata.Load()
}

func TestRunningTaskUsesSnapshotAfterDowngrade(t *testing.T) {
	eng, approval, tasks, st, base := testHarness(t)
	seedAccount(t, st, "p-ultra")

	task, snapshot, err := tasks.StartTask("acct-test", "m-ultra")
	if err != nil {
		t.Fatalf("启动任务失败: %v", err)
	}
	if snapshot.Entitlements.ContextWindow != 256000 || snapshot.Entitlements.Concurrency != 8 {
		t.Fatalf("快照权益错误: %+v", snapshot.Entitlements)
	}

	result, err := eng.Simulate(Request{
		AccountID:  "acct-test",
		Operation:  domain.OpDowngrade,
		TargetPlan: "p-free",
	})
	if err != nil {
		t.Fatalf("降级模拟失败: %v", err)
	}
	if len(result.TaskImpacts) != 1 {
		t.Fatalf("应有 1 条任务影响，实际 %d", len(result.TaskImpacts))
	}
	impact := result.TaskImpacts[0]
	if impact.TaskID != task.ID || impact.SnapshotID != snapshot.ID {
		t.Fatalf("任务影响未绑定正确快照: %+v", impact)
	}
	if impact.Impact != impactHardened {
		t.Fatalf("降级任务影响应为 hardened，实际 %s", impact.Impact)
	}

	if _, err := approval.Approve(result.ID); err != nil {
		t.Fatalf("审批降级失败: %v", err)
	}
	account, _ := st.LoadAccount("acct-test")
	if account.PlanID != "p-free" {
		t.Fatalf("审批后套餐应为 p-free，实际 %s", account.PlanID)
	}
	running, _ := st.LoadTask(task.ID)
	if running.Status != domain.TaskRunning || running.SnapshotID != snapshot.ID {
		t.Fatal("运行中任务必须保持运行并继续绑定原启动快照")
	}
	effective := account.EffectiveEntitlements(base)
	if contains(effective.Models, "m-ultra") {
		t.Fatal("降级后新权益不应再包含 m-ultra")
	}

	completed, err := tasks.CompleteTask(task.ID)
	if err != nil {
		t.Fatalf("完成任务失败: %v", err)
	}
	if completed.Status != domain.TaskCompleted || completed.CompletedAt == nil {
		t.Fatal("任务完成状态不正确")
	}
}

func TestTempGrantApprovalExpiryAndReject(t *testing.T) {
	eng, approval, _, st, base := testHarness(t)
	seedAccount(t, st, "p-pro")

	grantResult, err := eng.Simulate(Request{
		AccountID: "acct-test",
		Operation: domain.OpTempAuth,
		Grant: &domain.GrantSpec{
			Models:        []string{"m-ultra"},
			Tools:         []string{"t-vision"},
			ContextWindow: 200000,
			Concurrency:   10,
			TTL:           24 * time.Hour,
			Reason:        "临时项目",
		},
	})
	if err != nil {
		t.Fatalf("临时授权模拟失败: %v", err)
	}
	if grantResult.Grant == nil || !grantResult.Grant.ExpiresAt.Equal(base.Add(24*time.Hour)) {
		t.Fatalf("授权窗口错误: %+v", grantResult.Grant)
	}
	change, err := approval.Approve(grantResult.ID)
	if err != nil {
		t.Fatalf("审批临时授权失败: %v", err)
	}
	if change.Grant == nil || change.Grant.ChangeID != change.ID {
		t.Fatal("正式变更记录应包含临时授权并回链变更 ID")
	}
	account, _ := st.LoadAccount("acct-test")
	effective := account.EffectiveEntitlements(base)
	if effective.ContextWindow != 200000 || effective.Concurrency != 10 {
		t.Fatalf("授权生效后额度错误: %+v", effective)
	}
	if !contains(effective.Models, "m-ultra") || !contains(effective.Tools, "t-vision") {
		t.Fatalf("授权模型/工具未合并: %+v", effective)
	}
	expired := account.EffectiveEntitlements(base.Add(25 * time.Hour))
	if expired.ContextWindow != 128000 || expired.Concurrency != 3 {
		t.Fatalf("授权过期后应恢复基础权益，实际 %+v", expired)
	}
	if contains(expired.Models, "m-ultra") {
		t.Fatal("授权过期后 m-ultra 应移除")
	}

	rejectResult, err := eng.Simulate(Request{AccountID: "acct-test", Operation: domain.OpDeactivate})
	if err != nil {
		t.Fatalf("停用模拟失败: %v", err)
	}
	versionBefore, _ := st.LoadAccount("acct-test")
	if err := approval.Reject(rejectResult.ID, "不允许停用"); err != nil {
		t.Fatalf("拒绝失败: %v", err)
	}
	versionAfter, _ := st.LoadAccount("acct-test")
	if versionAfter.Version != versionBefore.Version || versionAfter.Status != domain.AccountActive {
		t.Fatal("拒绝模拟不得修改生产权益")
	}
	rejected, _ := st.LoadSimulation(rejectResult.ID)
	if rejected.Status != domain.SimRejected {
		t.Fatalf("模拟状态应为 rejected，实际 %s", rejected.Status)
	}
}

func TestDriftBlocksApproval(t *testing.T) {
	eng, approval, _, st, _ := testHarness(t)
	seedAccount(t, st, "p-pro")
	result, err := eng.Simulate(Request{
		AccountID:  "acct-test",
		Operation:  domain.OpUpgrade,
		TargetPlan: "p-ultra",
	})
	if err != nil {
		t.Fatalf("模拟失败: %v", err)
	}
	other, err := eng.Simulate(Request{
		AccountID:  "acct-test",
		Operation:  domain.OpDowngrade,
		TargetPlan: "p-free",
	})
	if err != nil {
		t.Fatalf("第二次模拟失败: %v", err)
	}
	if _, err := approval.Approve(other.ID); err != nil {
		t.Fatalf("审批降级失败: %v", err)
	}
	if _, err := approval.Approve(result.ID); err == nil {
		t.Fatal("生产已漂移，旧模拟审批必须被拦截")
	}
}

func TestReportRendersFromResultOnly(t *testing.T) {
	eng, _, _, st, _ := testHarness(t)
	seedAccount(t, st, "p-pro")
	result, err := eng.Simulate(Request{
		AccountID:  "acct-test",
		Operation:  domain.OpUpgrade,
		TargetPlan: "p-ultra",
	})
	if err != nil {
		t.Fatalf("模拟失败: %v", err)
	}
	cat, _ := mockLoadCatalog()
	data, err := report.Render(result, cat)
	if err != nil {
		t.Fatalf("渲染模拟页失败: %v", err)
	}
	html := string(data)
	for _, fragment := range []string{"productionTouched=false", "套餐权益模拟预览", result.ID, "Ultra 模型"} {
		if !strings.Contains(html, fragment) {
			t.Fatalf("模拟页缺少片段: %s", fragment)
		}
	}
}
