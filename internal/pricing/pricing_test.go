package pricing_test

import (
	"testing"

	"usageforecast/internal/domain"
	"usageforecast/internal/pricing"
)

func testBook() domain.PriceBook {
	return domain.PriceBook{
		Version:  "test-v1",
		Currency: "CNY",
		Models: []domain.ModelPrice{
			{
				ModelID: "m1", DisplayName: "Model One",
				InputPer1M: 10, OutputPer1M: 40, CacheWritePer1M: 12.5, CacheReadPer1M: 1.0,
				ToolPrices: []domain.ToolPrice{
					{Kind: "builtin", PerCall: 0.01},
					{Kind: "external", PerCall: 0.05},
				},
			},
		},
	}
}

func TestValidateAcceptsAndRejects(t *testing.T) {
	if err := pricing.Validate(testBook()); err != nil {
		t.Fatalf("valid book rejected: %v", err)
	}
	bad := testBook()
	bad.Version = ""
	if err := pricing.Validate(bad); err == nil {
		t.Fatal("expected error for empty version")
	}
	bad = testBook()
	bad.Models[0].InputPer1M = -1
	if err := pricing.Validate(bad); err == nil {
		t.Fatal("expected error for negative price")
	}
	bad = testBook()
	bad.Models = append(bad.Models, bad.Models[0])
	if err := pricing.Validate(bad); err == nil {
		t.Fatal("expected error for duplicate model")
	}
}

func TestSliceCostArithmeticAndDisjointCategories(t *testing.T) {
	book := testBook()
	q := pricing.QuantitySet{
		UncachedInput: domain.Range{Base: 1_000_000},
		Output:        domain.Range{Base: 500_000},
		CacheWrite:    domain.Range{Base: 2_000_000},
		CacheRead:     domain.Range{Base: 10_000_000},
		ToolByKind: map[string]domain.Range{
			"builtin":  {Base: 1000},
			"external": {Base: 200},
		},
	}
	cost, err := pricing.SliceCost(book, "m1", q)
	if err != nil {
		t.Fatal(err)
	}
	// input 1M * 10/1M = 10; output 0.5M * 40/1M = 20 -> token 30
	if cost.TokenCost.Base != 30 {
		t.Fatalf("token cost = %.4f, want 30", cost.TokenCost.Base)
	}
	// cache write 2M*12.5/1M=25; cache read 10M*1/1M=10 -> cache 35
	if cost.CacheCost.Base != 35 {
		t.Fatalf("cache cost = %.4f, want 35", cost.CacheCost.Base)
	}
	// tools 1000*0.01=10 + 200*0.05=10 -> 20
	if cost.ToolCost.Base != 20 {
		t.Fatalf("tool cost = %.4f, want 20", cost.ToolCost.Base)
	}
	if cost.TotalCost.Base != 85 {
		t.Fatalf("total = %.4f, want 85", cost.TotalCost.Base)
	}
	if cost.TokenCost.Base+cost.CacheCost.Base+cost.ToolCost.Base != cost.TotalCost.Base {
		t.Fatal("categories must sum to total")
	}
	// Intervals propagate endpoints linearly.
	q2 := q
	q2.UncachedInput = domain.Range{Low: 800_000, Base: 1_000_000, High: 1_200_000}
	c2, err := pricing.SliceCost(book, "m1", q2)
	if err != nil {
		t.Fatal(err)
	}
	if c2.InputCost.Low != 8 || c2.InputCost.High != 12 {
		t.Fatalf("input interval = %+v", c2.InputCost)
	}
}

func TestSliceCostUnknownModelOrTool(t *testing.T) {
	book := testBook()
	if _, err := pricing.SliceCost(book, "nope", pricing.QuantitySet{}); err == nil {
		t.Fatal("expected error for unknown model")
	}
	q := pricing.QuantitySet{ToolByKind: map[string]domain.Range{"mcp": {Base: 1}}}
	if _, err := pricing.SliceCost(book, "m1", q); err == nil {
		t.Fatal("expected error for unknown tool kind")
	}
}
