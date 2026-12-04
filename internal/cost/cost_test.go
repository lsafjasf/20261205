package cost_test

import (
	"strings"
	"testing"

	"costattribution/internal/cost"
	"costattribution/internal/pricing"
	"costattribution/internal/rules"
	"costattribution/internal/testutil"
)

func newEngine(t *testing.T) *cost.Engine {
	t.Helper()
	catalog, err := pricing.New(testutil.PriceCatalog())
	if err != nil {
		t.Fatal(err)
	}
	ruleResolver, err := rules.New(testutil.Rules())
	if err != nil {
		t.Fatal(err)
	}
	engine, err := cost.New(catalog, ruleResolver)
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func TestModelCallSplitsRetryCacheAndTool(t *testing.T) {
	engine := newEngine(t)
	asOf := testutil.At("2026-03-01T00:00:00Z")
	events := testutil.Events()

	first := engine.Cost(events[0], asOf)
	if !first.Total.Known {
		t.Fatalf("first call should be known: %v", first.MissingReasons)
	}
	if first.Call.Amount != 9 || first.Cache.Amount != 0.1 || first.Total.Amount != 9.1 {
		t.Fatalf("unexpected first call cost: %+v", first)
	}

	retry := engine.Cost(events[1], asOf)
	if retry.Call.Amount != 0 || retry.Retry.Amount != 9 || retry.Total.Amount != 9 {
		t.Fatalf("retry cost was not split: %+v", retry)
	}
	if !retry.Retried || retry.Rule != nil {
		t.Fatalf("unexpected retry metadata: %+v", retry)
	}

	tool := engine.Cost(events[2], asOf)
	if tool.ToolCost.Amount != 0.04 || tool.Total.Amount != 0.04 {
		t.Fatalf("tool fee mismatch: %+v", tool)
	}
}

func TestMissingPriceIsUnknownNotZero(t *testing.T) {
	engine := newEngine(t)
	asOf := testutil.At("2026-03-01T00:00:00Z")
	result := engine.Cost(testutil.Events()[4], asOf)
	if result.Total.Known {
		t.Fatal("missing model price must not be reported as a known zero")
	}
	if result.Call.Known || result.Cache.Known {
		t.Fatalf("missing components must remain unknown: %+v", result)
	}
	if !strings.Contains(strings.Join(result.MissingReasons, ";"), "gamma-3") {
		t.Fatalf("missing reason should identify the model: %v", result.MissingReasons)
	}
}

func TestToolPriceMissingIsUnknown(t *testing.T) {
	engine := newEngine(t)
	asOf := testutil.At("2026-03-01T00:00:00Z")
	result := engine.Cost(testutil.Events()[6], asOf)
	if result.Total.Known || result.ToolCost.Known {
		t.Fatalf("missing tool price must remain unknown: %+v", result)
	}
}

func TestManualRuleRequiresApprovalAndEffectiveWindow(t *testing.T) {
	engine := newEngine(t)
	asOf := testutil.At("2026-03-01T00:00:00Z")
	result := engine.Cost(testutil.Events()[3], asOf)
	if result.Team != "legacy-support" {
		t.Fatalf("approved rule was not applied: %+v", result)
	}
	if result.Rule == nil || result.Rule.Approval.Approver != "governance" ||
		result.Rule.Approval.ApprovedAt == nil {
		t.Fatal("rule application must retain approval metadata")
	}

	pending := engine.Cost(testutil.Events()[0], asOf)
	if pending.Team != "growth" || pending.Rule != nil {
		t.Fatalf("pending rule must not apply: %+v", pending)
	}

	expiredEvent := testutil.Model("expired-check", "2026-02-05T10:00:00Z", "search", "growth", "globex", "alpha-1", 100, 50, 0, 0, "")
	expired := engine.Cost(expiredEvent, testutil.At("2026-03-01T00:00:00Z"))
	if expired.Customer != "globex" || expired.Rule != nil {
		t.Fatalf("expired rule must not apply in February: %+v", expired)
	}
}

func TestMissingUsageIsUnknown(t *testing.T) {
	engine := newEngine(t)
	event := testutil.Model("no-usage", "2026-01-02T00:00:00Z", "search", "growth", "acme", "alpha-1", 0, 0, 0, 0, "")
	event.Usage = nil
	result := engine.Cost(event, testutil.At("2026-03-01T00:00:00Z"))
	if result.Total.Known {
		t.Fatal("missing usage must not be treated as zero usage")
	}
}
