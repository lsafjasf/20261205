package drift_test

import (
	"testing"
	"time"

	"github.com/lsafjasf/driftguard/internal/drift"
	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/seed"
	"github.com/lsafjasf/driftguard/internal/validate"
)

func fixedTime() time.Time {
	return time.Date(2026, 12, 5, 1, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

func TestDetectSeedScenarioCountsAndAttribution(t *testing.T) {
	baseline := seed.Baseline()
	actual := seed.Actual()
	if issues := validate.ValidateActual(*actual); validate.HasErrors(issues) {
		t.Fatalf("种子实际配置必须通过校验: %+v", issues)
	}
	report := drift.Detect(baseline, actual, validate.ValidateActual(*actual), fixedTime())
	s := report.Summary
	if s.Total != 10 {
		t.Errorf("漂移总数应为 10，got %d", s.Total)
	}
	if s.AutoFixable != 3 || s.ApprovalRequired != 7 {
		t.Errorf("自动修复/审批应为 3/7，got %d/%d", s.AutoFixable, s.ApprovalRequired)
	}
	if s.ManualConfirmed != 10 {
		t.Errorf("10 项都应匹配编辑日志，got %d", s.ManualConfirmed)
	}
	wantDims := map[string]int{
		model.DimensionRoute: 4, model.DimensionPrompt: 2,
		model.DimensionModel: 2, model.DimensionTool: 2,
	}
	for dim, want := range wantDims {
		if got := s.ByDimension[dim]; got != want {
			t.Errorf("维度 %s 漂移数应为 %d，got %d", dim, want, got)
		}
	}
	var critical int
	for _, d := range report.Drifts {
		if d.Severity == model.SeverityCritical {
			critical++
		}
	}
	if critical != 2 {
		t.Errorf("严重漂移应为 2（提示词注入 + shell 放行），got %d", critical)
	}

	byPath := map[string]model.Drift{}
	for _, d := range report.Drifts {
		byPath[d.Path] = d
	}
	upstream := byPath["routes[route-chat].upstream"]
	if upstream.ID == "" || upstream.Actor != "ops-zhang" || upstream.Origin != "manual-edit-log" {
		t.Errorf("路由上游漂移归因错误: %+v", upstream)
	}
	if upstream.AutoFixable {
		t.Error("路由上游变更不应自动修复")
	}
	timeout := byPath["routes[route-chat].timeoutMs"]
	if !timeout.AutoFixable || timeout.Baseline != 30000 || timeout.Actual != 120000 {
		t.Errorf("timeout 漂移应为自动修复且值正确: %+v", timeout)
	}
	shellAllow := byPath["toolPermissions[shell_exec].allowed"]
	if shellAllow.Severity != model.SeverityCritical || shellAllow.AutoFixable {
		t.Errorf("shell 放行应为严重且需审批: %+v", shellAllow)
	}
	prompt := byPath["prompts[prompt-support].template"]
	if prompt.Severity != model.SeverityCritical || prompt.Actor != "ops-zhang" {
		t.Errorf("被篡改提示词应为严重并归因 ops-zhang: %+v", prompt)
	}
}

func TestDriftIDsAreStableAcrossRuns(t *testing.T) {
	baseline := seed.Baseline()
	actual := seed.Actual()
	r1 := drift.Detect(baseline, actual, nil, fixedTime())
	r2 := drift.Detect(baseline, actual, nil, time.Now())
	if len(r1.Drifts) != len(r2.Drifts) {
		t.Fatal("两次检测漂移数量不一致")
	}
	for i := range r1.Drifts {
		if r1.Drifts[i].ID != r2.Drifts[i].ID || r1.Drifts[i].Path != r2.Drifts[i].Path {
			t.Fatalf("漂移 ID/顺序不稳定: %s/%s vs %s/%s",
				r1.Drifts[i].ID, r1.Drifts[i].Path, r2.Drifts[i].ID, r2.Drifts[i].Path)
		}
	}
}

func TestDetectRemovedEntity(t *testing.T) {
	baseline := seed.Baseline()
	actual := seed.Actual()
	actual.Config.Routes = actual.Config.Routes[:1] // 删除 route-embeddings
	report := drift.Detect(baseline, actual, nil, fixedTime())
	var removed *model.Drift
	for i := range report.Drifts {
		if report.Drifts[i].Path == "routes[route-embeddings]" {
			removed = &report.Drifts[i]
		}
	}
	if removed == nil || removed.Kind != model.ChangeRemoved || removed.AutoFixable {
		t.Fatalf("被删除路由应标记 removed 且进入审批: %+v", removed)
	}
}
