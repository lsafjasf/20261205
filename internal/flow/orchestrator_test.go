package flow_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/client"
	"tenantdeactivate/internal/flow"
	"tenantdeactivate/internal/mock"
	"tenantdeactivate/internal/seed"
	"tenantdeactivate/internal/state"
)

func setupFlow(t *testing.T, records, size int) (*state.Store, *mock.Server, *client.Client) {
	t.Helper()
	store, err := state.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, err := seed.Bootstrap(store, mock.DemoTenantID, "流程测试租户", records, size); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	mockServer := mock.NewServer()
	ts := httptest.NewServer(mockServer.Handler())
	t.Cleanup(ts.Close)
	return store, mockServer, client.New(ts.URL)
}

func runOrch(t *testing.T, store *state.Store, svc flow.MockService, faults state.FaultPlan) *state.TenantRecord {
	t.Helper()
	orch := flow.New(flow.Config{
		Store: store, TenantID: mock.DemoTenantID, Mock: svc,
		MockBaseURL: "http://mock.test", Faults: faults,
		Audit: audit.New(store), SegmentSize: 4,
	})
	rec, err := orch.Run(context.Background())
	if err != nil {
		t.Fatalf("Run 意外失败: %v", err)
	}
	return rec
}

// TestStageFailureBlocksCompletionAndResumes 验证 mock 返回 500 时
// 租户保持 frozen、完成时间为空；清除故障后重跑可恢复至 deactivated。
func TestStageFailureBlocksCompletionAndResumes(t *testing.T) {
	ctx := context.Background()
	store, mockServer, mockClient := setupFlow(t, 12, 4)

	// mock 侧在第一次撤销调用时返回 500（瞬时故障）。
	mockServer.SetFault("revoke_model_permission", 1)
	orch1 := flow.New(flow.Config{
		Store: store, TenantID: mock.DemoTenantID, Mock: mockClient,
		MockBaseURL: "http://mock.test", Audit: audit.New(store), SegmentSize: 4,
	})
	rec1, err := orch1.Run(ctx)
	if err == nil {
		t.Fatal("mock 故障时 Run 应返回错误")
	}
	if rec1.Status != state.TenantFrozen {
		t.Fatalf("失败后租户应保持 frozen，实际 %s", rec1.Status)
	}
	if rec1.Deactivation.CompletedAt != nil {
		t.Fatal("存在失败时不得标记完成")
	}
	st := rec1.Deactivation.Stages[flow.StageRevokeModels]
	if st == nil || st.Status != state.StageFailed || st.Attempts != 1 {
		t.Fatalf("撤销阶段状态错误: %+v", st)
	}
	if len(rec1.Deactivation.Failures) == 0 || rec1.Deactivation.LastError == nil {
		t.Fatal("失败原因应记入租户 JSON 结构")
	}

	// 第一次撤销失败发生在变更前：4 个权限仍为 granted。
	perms, err := mockClient.ListModelPermissions(ctx, mock.DemoTenantID)
	if err != nil {
		t.Fatalf("ListModelPermissions: %v", err)
	}
	for _, p := range perms {
		if p.Status != "granted" {
			t.Fatalf("故障前不应有撤销发生，%s=%s", p.ID, p.Status)
		}
	}

	// 故障窗口结束，全新编排器从检查点恢复。
	mockServer.SetFault("revoke_model_permission", 0)
	rec2 := runOrch(t, store, mockClient, state.FaultPlan{})
	if rec2.Status != state.TenantDeactivated || rec2.Deactivation.CompletedAt == nil {
		t.Fatalf("恢复后应完成: status=%s", rec2.Status)
	}
	for _, name := range flow.StageOrder {
		st := rec2.Deactivation.Stages[name]
		if st == nil || st.Status != state.StageDone {
			t.Fatalf("阶段 %s 未完成: %+v", name, st)
		}
	}

	// mock 侧资源全部进入停用终态。
	perms, _ = mockClient.ListModelPermissions(ctx, mock.DemoTenantID)
	for _, p := range perms {
		if p.Status != "revoked" {
			t.Fatalf("权限 %s 应为 revoked", p.ID)
		}
	}
	keys, _ := mockClient.ListAPIKeys(ctx, mock.DemoTenantID)
	active := 0
	for _, k := range keys {
		if k.Status == "active" {
			active++
		}
	}
	if active != 0 {
		t.Fatalf("仍有 %d 个 active API Key", active)
	}
	queues, _ := mockClient.ListQueues(ctx, mock.DemoTenantID)
	for _, q := range queues {
		if q.Status != "stopped" {
			t.Fatalf("队列 %s 应为 stopped", q.ID)
		}
	}

	// 分段任务与清除计划 JSON 均已落盘。
	var exportJob state.SegmentJob
	if err := state.LoadJSON(store.JobPath(mock.DemoTenantID, "export"), &exportJob); err != nil {
		t.Fatalf("导出检查点: %v", err)
	}
	if exportJob.Status != state.JobCompleted || len(exportJob.Segments) != 3 {
		t.Fatalf("导出任务状态错误: %+v", exportJob)
	}
	var purge state.PurgeSchedule
	if err := state.LoadJSON(store.PurgePath(mock.DemoTenantID), &purge); err != nil {
		t.Fatalf("清除计划: %v", err)
	}
	if purge.Status != state.PurgeScheduled || len(purge.ExportBundles) != 3 {
		t.Fatalf("清除计划错误: %+v", purge)
	}

	// 审计为最小必要信息：不得包含完整密钥样例或业务数据内容。
	entries, err := audit.New(store).Read(mock.DemoTenantID)
	if err != nil {
		t.Fatalf("ReadAudit: %v", err)
	}
	raw, _ := json.Marshal(entries)
	if strings.Contains(string(raw), "a1b2") || strings.Contains(string(raw), "生产推理密钥") {
		t.Fatalf("审计不得包含密钥提示或资源名称等非必要信息: %s", raw)
	}
	foundFailure := false
	for _, e := range entries {
		if e.Result == state.AuditFailure && e.Action == flow.StageRevokeModels {
			foundFailure = true
		}
	}
	if !foundFailure {
		t.Fatal("审计中应保留阶段失败记录")
	}

	// 再次运行幂等：已完成租户直接返回。
	rec3 := runOrch(t, store, mockClient, state.FaultPlan{})
	if rec3.Status != state.TenantDeactivated {
		t.Fatal("重复运行应保持 deactivated")
	}
}

// TestSegmentFaultBlocksCompletion 验证分段故障同样阻止完成，
// 且恢复运行后从断点继续并最终完成。
func TestSegmentFaultBlocksCompletion(t *testing.T) {
	store, _, mockClient := setupFlow(t, 8, 3)
	segmentFault := state.FaultPlan{Entries: []state.FaultEntry{
		{Target: "export", Segment: 0, FailTimes: 1},
	}}
	orch1 := flow.New(flow.Config{
		Store: store, TenantID: mock.DemoTenantID, Mock: mockClient,
		Audit: audit.New(store), SegmentSize: 3, Faults: segmentFault,
	})
	rec, err := orch1.Run(context.Background())
	if err == nil {
		t.Fatal("分段注入故障时 Run 应失败")
	}
	if rec.Status != state.TenantFrozen || rec.Deactivation.CompletedAt != nil {
		t.Fatal("分段失败必须阻止租户完成")
	}
	if deleteStage := rec.Deactivation.Stages[flow.StageDelete]; deleteStage != nil &&
		deleteStage.Status != state.StagePending {
		t.Fatal("删除阶段不应在导出失败后执行")
	}

	rec2 := runOrch(t, store, mockClient, state.FaultPlan{})
	if rec2.Status != state.TenantDeactivated {
		t.Fatalf("恢复后应完成， last error=%+v", rec2.Deactivation.LastError)
	}
}
