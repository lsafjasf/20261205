package status_test

import (
	"strings"
	"testing"
	"time"

	"tenantdeactivate/internal/state"
	"tenantdeactivate/internal/status"
)

func TestRenderFailedPageShowsFreezeAndReasons(t *testing.T) {
	now := time.Now()
	rec := &state.TenantRecord{
		TenantID: "t-page", Name: "页面测试", Status: state.TenantFrozen,
		FrozenAt: &now,
		Deactivation: &state.Deactivation{
			StartedAt: now,
			Stages: map[string]*state.StageState{
				"freeze":              {Name: "freeze", Status: state.StageDone, Summary: "租户已冻结"},
				"export_data":         {Name: "export_data", Status: state.StageFailed, Error: "导出分段 #2 失败（模拟）"},
				"delete_data":         {Name: "delete_data", Status: state.StagePending},
				"schedule_data_purge": {Name: "schedule_data_purge", Status: state.StagePending},
			},
			Failures:  []state.Failure{{Stage: "export_data", Segment: 2, Attempt: 1, Error: "导出分段 #2 失败（模拟）", At: now}},
			LastError: &state.Failure{Stage: "export_data", Segment: 2, Attempt: 1, Error: "导出分段 #2 失败（模拟）", At: now},
		},
	}
	job := &state.SegmentJob{
		TenantID: "t-page", Kind: "export", Status: state.JobFailed, TotalSegs: 3,
		Segments: []state.SegmentState{
			{Index: 0, Status: state.StageDone, Records: 5, Attempts: 1, Checksum: "abcdef1234567890", Artifact: "exports/t-page/segment-000.jsonl"},
			{Index: 1, Status: state.StageDone, Records: 5, Attempts: 1, Checksum: "1234567890abcdef", Artifact: "exports/t-page/segment-001.jsonl"},
			{Index: 2, Status: state.StageFailed, Records: 5, Attempts: 1, Error: "导出分段 #2 失败（模拟）"},
		},
	}
	page := status.Render(status.Bundle{Tenant: rec, ExportJob: job, AuditCount: 12, Artifacts: []string{"tenants/t-page.json"}})
	for _, want := range []string{"租户停用状态页", "冻结 frozen", "[FAIL]", "export_data", "失败原因", "导出分段 #2 失败（模拟）", "segment-000.jsonl", "审计条目: 12"} {
		if !strings.Contains(page, want) {
			t.Errorf("状态页缺少关键内容 %q\n--- page ---\n%s", want, page)
		}
	}
}

func TestRenderCompletedPage(t *testing.T) {
	now := time.Now()
	completed := now.Add(time.Minute)
	rec := &state.TenantRecord{
		TenantID: "t-done", Name: "完成租户", Status: state.TenantDeactivated,
		FrozenAt: &now,
		Deactivation: &state.Deactivation{
			StartedAt: now, CompletedAt: &completed,
			Stages: map[string]*state.StageState{
				"freeze":                   {Status: state.StageDone, Summary: "租户已冻结"},
				"revoke_model_permissions": {Status: state.StageDone, Summary: "撤销模型权限 4 项"},
			},
		},
	}
	page := status.Render(status.Bundle{Tenant: rec})
	if !strings.Contains(page, "已停用 deactivated") {
		t.Fatalf("完成页应显示已停用: \n%s", page)
	}
	if strings.Contains(page, "[FAIL]") {
		t.Fatalf("完成页不应出现失败标记")
	}
}

func TestRenderMissingTenant(t *testing.T) {
	page := status.Render(status.Bundle{})
	if !strings.Contains(page, "尚未找到租户状态记录") {
		t.Fatalf("空状态页应有提示: %s", page)
	}
}
