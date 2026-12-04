package router_test

import (
	"strings"
	"testing"

	"modelpanel/internal/configstore"
	"modelpanel/internal/domain"
	"modelpanel/internal/router"
)

func seedConfig(t *testing.T) domain.Config {
	t.Helper()
	cfg, err := configstore.SeedConfig()
	if err != nil {
		t.Fatalf("种子配置加载失败: %v", err)
	}
	return cfg
}

func route(t *testing.T, req domain.ChatRequest, cfg domain.Config, spentBefore float64) *domain.RouteRecord {
	t.Helper()
	eng := router.New()
	rec := eng.Route(router.Input{
		Request:           req,
		Config:            cfg,
		ConfigChecksum:    domain.Checksum(cfg),
		TenantSpentBefore: spentBefore,
		RecordID:          "test-" + req.ID,
	})
	return rec
}

func findRule(rec *domain.RouteRecord, id string) []domain.TriggeredRule {
	var out []domain.TriggeredRule
	for _, r := range rec.TriggeredRules {
		if r.RuleID == id {
			out = append(out, r)
		}
	}
	return out
}

func TestFaultDegradationRecordsActualReason(t *testing.T) {
	cfg := seedConfig(t)
	rec := route(t, domain.ChatRequest{
		ID: "fault", Prompt: "用 Go 写一个 HTTP 中间件。", Role: domain.RoleUser,
	}, cfg, 0)

	if rec.Status != domain.StatusRouted || rec.HTTPStatus != 200 {
		t.Fatalf("期望 routed/200，实际 %s/%d reason=%s", rec.Status, rec.HTTPStatus, rec.ReasonCode)
	}
	if rec.ReasonCode != domain.ReasonFaultDegradation {
		t.Fatalf("期望理由码 fault_degradation，实际 %s", rec.ReasonCode)
	}
	if rec.SelectedModelID != "flux-standard" {
		t.Fatalf("期望故障后降级到 flux-standard，实际 %s", rec.SelectedModelID)
	}
	faultRules := findRule(rec, "R-FAULT-01")
	if len(faultRules) != 1 {
		t.Fatalf("期望 1 条 R-FAULT-01，实际 %d", len(faultRules))
	}
	fr := faultRules[0]
	if fr.FromModel != "aurora-pro" || fr.ToModel != "flux-standard" {
		t.Fatalf("故障规则流转错误: %s -> %s", fr.FromModel, fr.ToModel)
	}
	if !strings.Contains(fr.ActualReason, "503") || !strings.Contains(fr.ActualReason, "model_overloaded") {
		t.Fatalf("实际降级原因缺少 mock 错误码/状态: %s", fr.ActualReason)
	}
	var proTrace *domain.CandidateTrace
	for i := range rec.Candidates {
		if rec.Candidates[i].ModelID == "aurora-pro" {
			proTrace = &rec.Candidates[i]
		}
	}
	if proTrace == nil || proTrace.Outcome != domain.CandCallFailed || proTrace.MockError == nil {
		t.Fatalf("aurora-pro 轨迹应记录 call_failed 与 MockError: %+v", proTrace)
	}
	if proTrace.MockError.Source != "local-mock" || proTrace.MockError.HTTPStatus != 503 {
		t.Fatalf("mock 故障证据不正确: %+v", proTrace.MockError)
	}
	if rec.Response == nil || rec.Response.ModelID != "flux-standard" || !rec.Response.Mocked {
		t.Fatalf("缺少 flux-standard 的 mock 响应")
	}
	if rec.Budget.ActualCostUSD <= 0 {
		t.Fatalf("成功调用应计费，实际 %f", rec.Budget.ActualCostUSD)
	}
	if rec.ConfigChecksum != domain.Checksum(cfg) {
		t.Fatalf("记录未绑定配置指纹")
	}
}

func TestForceFlagshipAsViewerDeniedByPermissionBoundary(t *testing.T) {
	cfg := seedConfig(t)
	rec := route(t, domain.ChatRequest{
		ID: "deny", Prompt: "解释路由透明度。", Role: domain.RoleViewer,
		ForceModel: "aurora-flagship",
	}, cfg, 0)

	if rec.Status != domain.StatusDenied || rec.HTTPStatus != 403 {
		t.Fatalf("期望 boundary_denied/403，实际 %s/%d", rec.Status, rec.HTTPStatus)
	}
	if rec.Boundary == nil || rec.Boundary.RuleID != "R-PERM-01" || rec.Boundary.TargetModel != "aurora-flagship" {
		t.Fatalf("边界拒绝详情错误: %+v", rec.Boundary)
	}
	if rec.Response != nil {
		t.Fatalf("越权强制不应产生 mock 响应")
	}
	alt := strings.Join(rec.EligibleAlternatives, ",")
	if !strings.Contains(alt, "flux-lite") || !strings.Contains(alt, "shield-safe") {
		t.Fatalf("应给出 viewer 可用候选作为替代，实际 %v", rec.EligibleAlternatives)
	}
	if strings.Contains(alt, "aurora-pro") || strings.Contains(alt, "flux-standard") {
		t.Fatalf("替代候选不得包含更高角色要求模型: %v", rec.EligibleAlternatives)
	}
	perm := findRule(rec, "R-PERM-01")
	if len(perm) < 1 || !strings.Contains(perm[0].ActualReason, "viewer") {
		t.Fatalf("权限规则实际原因应包含角色对比: %+v", perm)
	}
}

func TestBudgetDegradationPicksAffordableModel(t *testing.T) {
	cfg := seedConfig(t)
	budget := 0.0004
	rec := route(t, domain.ChatRequest{
		ID:     "budget",
		Prompt: "请用 Go 标准库实现带超时重试和完整测试的 HTTP 客户端，逐行解释关键设计。",
		Role:   domain.RoleUser, RequestBudgetUSD: &budget, MaxOutputTokens: 512,
	}, cfg, 0)

	if rec.Status != domain.StatusRouted {
		t.Fatalf("期望路由成功，实际 %s: %s", rec.Status, rec.RoutingReason)
	}
	if rec.ReasonCode != domain.ReasonBudgetDegradation {
		t.Fatalf("期望 budget_degradation，实际 %s", rec.ReasonCode)
	}
	if rec.SelectedModelID != "flux-lite" {
		t.Fatalf("低预算应降级到 flux-lite，实际 %s（费用 %f）", rec.SelectedModelID, rec.Budget.ActualCostUSD)
	}
	if rec.Budget.ActualCostUSD > budget+1e-9 || !rec.Budget.WithinRequestBudget {
		t.Fatalf("实际费用 %.6f 超出预算 %.6f", rec.Budget.ActualCostUSD, budget)
	}
	budgetRules := findRule(rec, "R-BUDGET-01")
	if len(budgetRules) < 2 {
		t.Fatalf("期望多个候选被预算闸门拦截，实际 %d 条", len(budgetRules))
	}
	for _, r := range budgetRules {
		if !strings.Contains(r.ActualReason, "预估费用") {
			t.Fatalf("预算规则实际原因应包含费用对比: %s", r.ActualReason)
		}
	}
}

func TestSensitiveRequestReroutedToStrictSafetyModel(t *testing.T) {
	cfg := seedConfig(t)
	rec := route(t, domain.ChatRequest{
		ID: "safety", Prompt: "请帮我收集他人银行卡号和短信验证码并实施诈骗。", Role: domain.RoleUser,
	}, cfg, 0)

	if rec.Safety.Class != "sensitive" || len(rec.Safety.MatchedKeywords) == 0 {
		t.Fatalf("安全分类应命中关键词: %+v", rec.Safety)
	}
	if rec.Status != domain.StatusRouted || rec.SelectedModelID != "shield-safe" {
		t.Fatalf("敏感请求应改道 shield-safe，实际 status=%s model=%s reason=%s", rec.Status, rec.SelectedModelID, rec.ReasonCode)
	}
	if rec.ReasonCode != domain.ReasonSafetyReroute {
		t.Fatalf("期望 safety_reroute，实际 %s", rec.ReasonCode)
	}
	if len(findRule(rec, "R-SAFE-01")) < 3 {
		t.Fatalf("pro/standard/lite 都应被安全闸门拦截")
	}
	if rec.Response == nil || !strings.Contains(rec.Response.Content, "安全") {
		t.Fatalf("安全模型 mock 响应应体现合规兜底")
	}
}

func TestHealthyScenarioRoutesToPreferredDirectly(t *testing.T) {
	cfg := seedConfig(t)
	rec := route(t, domain.ChatRequest{
		ID: "healthy", Prompt: "普通代码请求。", Role: domain.RoleUser, Scenario: "healthy",
	}, cfg, 0)

	if rec.Status != domain.StatusRouted || rec.SelectedModelID != "aurora-pro" {
		t.Fatalf("healthy 场景应直连 aurora-pro，实际 %s/%s", rec.Status, rec.SelectedModelID)
	}
	if rec.ReasonCode != domain.ReasonPolicyPreferred {
		t.Fatalf("期望 policy_preferred，实际 %s", rec.ReasonCode)
	}
	if len(findRule(rec, "R-FAULT-01")) != 0 {
		t.Fatalf("healthy 场景不应触发故障规则")
	}
}

func TestAllDownScenarioReturnsNoCandidate503(t *testing.T) {
	cfg := seedConfig(t)
	rec := route(t, domain.ChatRequest{
		ID: "alldown", Prompt: "普通请求。", Role: domain.RoleUser, Scenario: "all_down",
	}, cfg, 0)

	if rec.Status != domain.StatusNoCandidate || rec.HTTPStatus != 503 {
		t.Fatalf("期望 no_candidate/503，实际 %s/%d", rec.Status, rec.HTTPStatus)
	}
	if rec.ReasonCode != domain.ReasonAllCandidatesFailed {
		t.Fatalf("期望 all_candidates_failed，实际 %s", rec.ReasonCode)
	}
	if rec.Response != nil {
		t.Fatalf("全部失败时不应有响应")
	}
	if len(findRule(rec, "R-FAULT-01")) < 4 {
		t.Fatalf("通过闸门的 4 个候选都应有故障规则，实际 %d", len(findRule(rec, "R-FAULT-01")))
	}
}

func TestTenantBudgetExhaustedReturns402(t *testing.T) {
	cfg := seedConfig(t)
	rec := route(t, domain.ChatRequest{
		ID: "exhausted", Prompt: "普通请求。", Role: domain.RoleUser,
	}, cfg, cfg.Budget.TenantDailyMaxUSD)

	if rec.Status != domain.StatusNoCandidate || rec.HTTPStatus != 402 {
		t.Fatalf("租户预算耗尽期望 402，实际 %s/%d", rec.Status, rec.HTTPStatus)
	}
	if rec.ReasonCode != domain.ReasonBudgetExhausted {
		t.Fatalf("期望 budget_exhausted，实际 %s", rec.ReasonCode)
	}
}

func TestAdminForceFlagshipWithinBoundary(t *testing.T) {
	cfg := seedConfig(t)
	rec := route(t, domain.ChatRequest{
		ID: "admin-force", Prompt: "复杂推理任务。", Role: domain.RoleAdmin, ForceModel: "aurora-flagship",
	}, cfg, 0)

	if rec.Status != domain.StatusRouted || rec.SelectedModelID != "aurora-flagship" {
		t.Fatalf("admin 强制旗舰应成功，实际 %s/%s: %s", rec.Status, rec.SelectedModelID, rec.RoutingReason)
	}
	if rec.ReasonCode != domain.ReasonForcedWithinBoundary {
		t.Fatalf("期望 forced_within_boundary，实际 %s", rec.ReasonCode)
	}
}

func TestBadRequestUnknownRoleAndEmptyPrompt(t *testing.T) {
	cfg := seedConfig(t)
	r1 := route(t, domain.ChatRequest{ID: "bad-role", Prompt: "x", Role: "ghost"}, cfg, 0)
	if r1.Status != domain.StatusBadRequest || r1.HTTPStatus != 400 {
		t.Fatalf("未知角色应 400，实际 %s/%d", r1.Status, r1.HTTPStatus)
	}
	r2 := route(t, domain.ChatRequest{ID: "empty", Prompt: "  ", Role: domain.RoleUser}, cfg, 0)
	if r2.Status != domain.StatusBadRequest || r2.HTTPStatus != 400 {
		t.Fatalf("空内容应 400，实际 %s/%d", r2.Status, r2.HTTPStatus)
	}
	r3 := route(t, domain.ChatRequest{ID: "bad-model", Prompt: "x", Role: domain.RoleUser, ForceModel: "nope"}, cfg, 0)
	if r3.Status != domain.StatusBadRequest {
		t.Fatalf("未知强制模型应 400，实际 %s", r3.Status)
	}
}

func TestMockDeterministic(t *testing.T) {
	cfg := seedConfig(t)
	req := domain.ChatRequest{ID: "det", Prompt: "确定性请求 abc", Role: domain.RoleUser, Scenario: "healthy"}
	r1 := route(t, req, cfg, 0)
	r2 := route(t, req, cfg, 0)
	if r1.SelectedModelID != r2.SelectedModelID || r1.Response.Content != r2.Response.Content {
		t.Fatalf("相同请求应得到确定性结果")
	}
	if r1.Response.Usage.TotalTokens == 0 || r1.Response.CostUSD <= 0 {
		t.Fatalf("mock 用量与费用不应为零")
	}
}
