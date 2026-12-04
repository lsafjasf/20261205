package billing

import (
	"errors"
	"testing"
	"time"
)

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse time %q: %v", value, err)
	}
	return parsed
}

func baseRule(t *testing.T, version string, from string) PriceRule {
	t.Helper()
	return PriceRule{
		ToolKind:      ToolKindBuiltin,
		ToolName:      "summarize",
		ToolVersion:   version,
		Currency:      DefaultCurrency,
		EffectiveFrom: mustTime(t, from),
		ResultPrices: map[CallResult]int64{
			ResultSuccess: 120,
			ResultFailure: 0,
			ResultTimeout: 30,
		},
	}
}

func TestResolvePriceRuleByEffectivePeriod(t *testing.T) {
	old := baseRule(t, "1.0.0", "2026-01-01T00:00:00Z")
	closeAt := mustTime(t, "2027-01-01T00:00:00Z")
	old.EffectiveTo = &closeAt
	newer := baseRule(t, "1.0.0", "2027-01-01T00:00:00Z")
	newer.ResultPrices = map[CallResult]int64{
		ResultSuccess: 80,
		ResultFailure: 0,
		ResultTimeout: 20,
	}
	rules := []PriceRule{old, newer}
	if err := ValidatePriceRules(rules); err != nil {
		t.Fatalf("rules should not overlap: %v", err)
	}

	before := mustTime(t, "2026-12-05T00:00:00Z")
	rule, err := ResolvePriceRule(rules, ToolKindBuiltin, "summarize", "1.0.0", before)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rule.PriceFor(ResultSuccess), int64(120); got != want {
		t.Fatalf("old success price = %d, want %d", got, want)
	}

	after := mustTime(t, "2027-01-02T00:00:00Z")
	rule, err = ResolvePriceRule(rules, ToolKindBuiltin, "summarize", "1.0.0", after)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rule.PriceFor(ResultSuccess), int64(80); got != want {
		t.Fatalf("new success price = %d, want %d", got, want)
	}
}

func TestResolvePriceRuleFutureRuleDoesNotApplyEarly(t *testing.T) {
	rule := baseRule(t, "2.0.0", "2027-01-01T00:00:00Z")
	_, err := ResolvePriceRule([]PriceRule{rule}, ToolKindBuiltin, "summarize", "2.0.0",
		mustTime(t, "2026-12-01T00:00:00Z"))
	if !errors.Is(err, ErrNoPriceRule) {
		t.Fatalf("expected ErrNoPriceRule, got %v", err)
	}
}

func TestAddPriceRuleClosesOpenEndedPredecessor(t *testing.T) {
	state := State{}
	first := baseRule(t, "1.0.0", "2026-01-01T00:00:00Z")
	if _, err := AddPriceRule(&state, first, mustTime(t, "2026-01-01T00:00:00Z")); err != nil {
		t.Fatal(err)
	}

	change := baseRule(t, "1.0.0", "2027-01-01T00:00:00Z")
	change.ResultPrices = map[CallResult]int64{ResultSuccess: 80}
	if _, err := AddPriceRule(&state, change, mustTime(t, "2026-12-05T00:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if len(state.PriceRules) != 2 {
		t.Fatalf("got %d rules, want 2", len(state.PriceRules))
	}
	predecessor := state.PriceRules[0]
	if predecessor.EffectiveTo == nil {
		t.Fatal("predecessor should have been closed")
	}
	if want := mustTime(t, "2027-01-01T00:00:00Z"); !predecessor.EffectiveTo.Equal(want) {
		t.Fatalf("predecessor closes at %s, want %s", predecessor.EffectiveTo, want)
	}
}

func TestAddPriceRuleRejectsOverlappingScheduledPeriod(t *testing.T) {
	state := State{}
	first := baseRule(t, "1.0.0", "2026-01-01T00:00:00Z")
	if _, err := AddPriceRule(&state, first, time.Now()); err != nil {
		t.Fatal(err)
	}
	scheduled := baseRule(t, "1.0.0", "2027-01-01T00:00:00Z")
	if _, err := AddPriceRule(&state, scheduled, time.Now()); err != nil {
		t.Fatal(err)
	}
	middle := baseRule(t, "1.0.0", "2026-06-01T00:00:00Z")
	_, err := AddPriceRule(&state, middle, time.Now())
	if err == nil {
		t.Fatal("expected overlap to be rejected")
	}
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected ValidationError, got %T: %v", err, err)
	}
}

func TestNormalizePriceRuleValidatesResultPrices(t *testing.T) {
	rule := baseRule(t, "1.0.0", "2026-01-01T00:00:00Z")
	rule.ResultPrices = map[CallResult]int64{ResultFailure: 100}
	if err := NormalizePriceRule(&rule, time.Now()); err == nil {
		t.Fatal("expected missing success price to fail validation")
	}
	rule.ResultPrices = map[CallResult]int64{ResultSuccess: -1}
	if err := NormalizePriceRule(&rule, time.Now()); err == nil {
		t.Fatal("expected negative price to fail validation")
	}
}
