package service_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/seed"
	"github.com/lsafjasf/driftguard/internal/service"
	"github.com/lsafjasf/driftguard/internal/state"
)

func seedService(t *testing.T) (string, *state.Root, *service.Service) {
	t.Helper()
	dir := t.TempDir()
	root, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Seed(root, true); err != nil {
		t.Fatal(err)
	}
	svc, err := service.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, root, svc
}

func TestFixPipelinePreservesBaselineAndWritesApprovalJSON(t *testing.T) {
	dir, root, svc := seedService(t)
	outcome, err := svc.Fix(seed.TenantID, false)
	if err != nil {
		t.Fatalf("Fix 失败: %v", err)
	}
	fr := outcome.FixReport
	if len(fr.Applied) != 3 {
		t.Errorf("应自动修复 3 项，got %d: %+v", len(fr.Applied), fr.Applied)
	}
	if fr.ApprovalCount != 7 || len(fr.ApprovalIDs) != 7 {
		t.Errorf("应 7 项审批，got count=%d ids=%d", fr.ApprovalCount, len(fr.ApprovalIDs))
	}
	if !fr.BaselinePreserved || fr.BaselineHashBefore != fr.BaselineHashAfter {
		t.Errorf("基线哈希必须前后一致: before=%s after=%s preserved=%v",
			fr.BaselineHashBefore, fr.BaselineHashAfter, fr.BaselinePreserved)
	}

	parseTime := func(s string) time.Time {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("时间解析失败 %q: %v", s, err)
		}
		return tm
	}
	if !(parseTime(fr.DetectedAt).Before(parseTime(fr.PreviewCompletedAt)) ||
		parseTime(fr.DetectedAt).Equal(parseTime(fr.PreviewCompletedAt))) {
		t.Error("检测时间应不晚于预览完成时间")
	}
	if parseTime(fr.PreviewCompletedAt).After(parseTime(fr.FixStartedAt)) {
		t.Error("预览必须在修复开始前完成")
	}

	actual, err := root.LoadActual(seed.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]model.Route{}
	for _, r := range actual.Config.Routes {
		routes[r.ID] = r
	}
	if routes["route-chat"].TimeoutMS != 30000 {
		t.Errorf("route-chat.timeoutMs 应恢复 30000，got %d", routes["route-chat"].TimeoutMS)
	}
	if routes["route-embeddings"].RateLimitRPM != 300 {
		t.Errorf("route-embeddings.rateLimitRpm 应恢复 300，got %d", routes["route-embeddings"].RateLimitRPM)
	}
	if routes["route-chat"].Upstream != "https://shadow-gateway.example.net/v1" {
		t.Error("审批类路由上游漂移不应被自动回退")
	}
	models := map[string]model.Model{}
	for _, m := range actual.Config.Models {
		models[m.ID] = m
	}
	if models["model-gpt-4o"].MaxTokens != 4096 {
		t.Errorf("maxTokens 应恢复 4096，got %d", models["model-gpt-4o"].MaxTokens)
	}
	tools := map[string]model.ToolPermission{}
	for _, tool := range actual.Config.ToolPermissions {
		tools[tool.ToolName] = tool
	}
	if !tools["shell_exec"].Allowed || tools["shell_exec"].Scopes[0] != "execute" {
		t.Error("shell 权限升级属于审批项，修复不得自动回退")
	}

	queue, err := root.LoadApprovalQueue(seed.TenantID)
	if err != nil {
		t.Fatalf("审批 JSON 应存在且可读: %v", err)
	}
	if queue.Count != 7 || queue.Status != "pending" {
		t.Errorf("审批队列状态错误: count=%d status=%s", queue.Count, queue.Status)
	}
	dims := map[string]bool{}
	for _, item := range queue.Items {
		dims[item.Dimension] = true
		if item.Status != "pending" || item.ApprovalID == "" || item.SuggestedAction == "" {
			t.Errorf("审批项字段不完整: %+v", item)
		}
	}
	for _, dim := range []string{model.DimensionRoute, model.DimensionPrompt, model.DimensionModel, model.DimensionTool} {
		if !dims[dim] {
			t.Errorf("审批 JSON 必须覆盖维度 %s", dim)
		}
	}

	baselineInfo, err := os.Stat(filepath.Join(dir, "baselines", seed.TenantID, "v0001.json"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := baselineInfo.Mode().Perm(); perm != 0o444 {
		t.Errorf("基线文件权限应为 0444，got %o", perm)
	}
	for _, path := range []string{fr.ApprovalFile, fr.DriftArtifact, fr.PreviewArtifact,
		filepath.Join(dir, "reports", seed.TenantID, "fix-latest.json"),
		filepath.Join(dir, "approvals", seed.TenantID, "approval-history.jsonl")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("产物应存在 %s: %v", path, err)
		}
	}
	var latestFix model.FixReport
	if err := root.ReadJSON(filepath.Join(dir, "reports", seed.TenantID, "fix-latest.json"), &latestFix); err != nil {
		t.Fatal(err)
	}
	if !latestFix.BaselinePreserved {
		t.Error("fix-latest 报告应记录基线保留")
	}
}

func TestDryRunDoesNotMutateOrWrite(t *testing.T) {
	dir, root, svc := seedService(t)
	outcome, err := svc.Fix(seed.TenantID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(outcome.FixReport.Applied) != 3 {
		t.Errorf("dry-run 应给出 3 条计划动作，got %d", len(outcome.FixReport.Applied))
	}
	if _, err := os.Stat(root.ApprovalQueuePath(seed.TenantID)); !os.IsNotExist(err) {
		t.Fatal("dry-run 不得写入审批 JSON")
	}
	if _, err := os.Stat(filepath.Join(dir, "reports", seed.TenantID, "fix-latest.json")); !os.IsNotExist(err) {
		t.Fatal("dry-run 不得写入修复报告")
	}
	actual, err := root.LoadActual(seed.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	if actual.Config.Routes[0].TimeoutMS != 120000 {
		t.Errorf("dry-run 不得修改实际配置，timeout 仍应为 120000，got %d", actual.Config.Routes[0].TimeoutMS)
	}
}

func TestApprovalDecisionUpdatesJSON(t *testing.T) {
	_, _, svc := seedService(t)
	outcome, err := svc.Fix(seed.TenantID, false)
	if err != nil {
		t.Fatal(err)
	}
	approvalID := outcome.Queue.Items[0].ApprovalID
	queue, err := svc.DecideApproval(seed.TenantID, approvalID, "approved", "reviewer-wang", "确认灰度")
	if err != nil {
		t.Fatal(err)
	}
	if queue.Items[0].Status != "approved" || queue.Items[0].DecidedBy != "reviewer-wang" {
		t.Errorf("审批决策未生效: %+v", queue.Items[0])
	}
	if _, err := svc.DecideApproval(seed.TenantID, "APV-NOPE", "approved", "x", ""); err == nil {
		t.Fatal("不存在的审批号应报错")
	}
}
