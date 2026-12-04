package report_test

import (
	"strings"
	"testing"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/forecast"
	"usageforecast/internal/mock"
	"usageforecast/internal/report"
)

func renderResult(t *testing.T) *domain.Result {
	t.Helper()
	h := mock.GenerateHistory(42)
	scenarios, cv := mock.TrafficScenarios(h, 42)
	tools := []domain.ToolPrice{{Kind: "builtin", PerCall: .002}, {Kind: "external", PerCall: .015}, {Kind: "mcp", PerCall: .008}}
	book := domain.PriceBook{Version: "pv-test", Currency: "CNY", Models: []domain.ModelPrice{
		{ModelID: "gpt-4o", DisplayName: "GPT-4o", InputPer1M: 18, OutputPer1M: 72, CacheWritePer1M: 22.5, CacheReadPer1M: 2.7, ToolPrices: tools},
		{ModelID: "claude-sonnet-4", DisplayName: "Claude", InputPer1M: 15, OutputPer1M: 75, CacheWritePer1M: 18.75, CacheReadPer1M: 1.5, ToolPrices: tools},
		{ModelID: "deepseek-chat", DisplayName: "DeepSeek", InputPer1M: 2, OutputPer1M: 8, CacheWritePer1M: 2.5, CacheReadPer1M: .5, ToolPrices: tools},
	}}
	res, err := forecast.Build(forecast.BuildInput{
		RunID: "render-run", Now: time.Now(), History: h, CycleID: "2026-12",
		CycleStart: mock.NextCycleStart, CycleDays: 30, Book: book,
		Budgets:   domain.BudgetDoc{Entries: []domain.BudgetEntry{{ID: "T", Scope: "total", High: 1_000_000}}},
		Scenarios: scenarios, VolatilityCV: cv, TrafficShock: .15,
		Reconciliation: &domain.ReconciliationSummary{LastBatchID: "BF-1", BackfillCount: 1, DeviationCount: 432, MaxAbsDeltaPct: .12, CorrectedSlices: 48, AppliedToResult: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRenderContainsPageContent(t *testing.T) {
	res := renderResult(t)
	priceLog := domain.PriceVersionLog{Versions: []domain.PriceVersionRecord{
		{Version: "pv-test", CreatedAt: "2026-12-05T00:00:00Z", Operator: "ops", Reason: "test", Source: "config", Book: res.PriceBook},
	}}
	trafficLog := domain.TrafficVersionLog{Adjustments: []domain.TrafficAdjustment{
		{VersionID: "tv-1", CreatedAt: "2026-12-05T00:00:00Z", Operator: "owner", Reason: "launch", Scope: "feature:agent", Factor: 1.12, Source: "cli-adjust"},
	}}
	htmlBytes, err := report.RenderBytes(res, priceLog, trafficLog)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	page := string(htmlBytes)
	for _, want := range []string{
		"AI 用量预测页",
		"不能替代真实账单",
		"功能 × 模型 × 上下文长度",
		"流量敏感度（本地 mock 情景）",
		"实际数据回填与偏差更新",
		"人工价格调整版本",
		"人工流量调整版本",
		"pv-test",
		"tv-1",
		`<svg`,
		"智能对话", "代码评审", "知识检索问答", "工具编排 Agent",
		"1K–8K", "128K–256K",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q", want)
		}
	}
	if strings.Contains(page, "{{") || strings.Contains(page, "}}") {
		t.Error("page contains unrendered template actions")
	}
}

func TestFormatters(t *testing.T) {
	if got := report.FormatMoney(12345.6); got != "¥12,345.60" {
		t.Fatalf("FormatMoney = %q", got)
	}
	if got := report.FormatTokens(250_000_000); got != "2.50 亿" {
		t.Fatalf("FormatTokens = %q", got)
	}
	if got := report.FormatPct(0.123); got != "+12.3%" {
		t.Fatalf("FormatPct = %q", got)
	}
}
