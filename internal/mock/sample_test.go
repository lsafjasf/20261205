package mock

import "testing"

func TestEstimateCostDeterministicAndPositive(t *testing.T) {
	event := SampleEvents()[2] // evt-003, cache bypass
	first := EstimateCost(event)
	second := EstimateCost(event)

	if !first.Estimated || first.Source != "local-mock-estimate" {
		t.Fatal("estimate must be explicitly marked")
	}
	if first.TokenCents == nil || first.ToolCents == nil || first.CacheCents == nil {
		t.Fatal("estimated amounts must be complete, never nil/zero-assumed")
	}
	if *first.TokenCents != *second.TokenCents || *first.ToolCents != *second.ToolCents ||
		*first.CacheCents != *second.CacheCents {
		t.Fatal("mock estimates must be reproducible for the same event")
	}
	if *first.TokenCents <= 0 || *first.ToolCents <= 0 {
		t.Fatal("usage-bearing cost lines must stay strictly positive")
	}
	// Cache bypass legitimately bills zero; the service attaches a voucher.
	if *first.CacheCents != 0 {
		t.Fatalf("cache bypass expected zero cache cost, got %d", *first.CacheCents)
	}
}

func TestPricingCeilingRoundsUsageToAtLeastOneCent(t *testing.T) {
	if got := TokenCostCents("gpt-4o", 1, 0); got != 1 {
		t.Fatalf("smallest token usage should bill 1 cent, got %d", got)
	}
	if got := ToolCostCents("search", 0); got != 0 {
		t.Fatalf("no tool call must be zero, got %d", got)
	}
	if got := CacheCostCents("gpt-4o", "miss", 100); got != 0 {
		t.Fatalf("cache miss must not charge cache cost, got %d", got)
	}
}
