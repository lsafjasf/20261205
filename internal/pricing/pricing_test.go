package pricing_test

import (
	"testing"

	"costattribution/internal/domain"
	"costattribution/internal/pricing"
	"costattribution/internal/testutil"
)

func TestAffectedPricesOnlyForChangedVersionInterval(t *testing.T) {
	oldCatalog, err := pricing.New(testutil.PriceCatalog())
	if err != nil {
		t.Fatal(err)
	}
	newData := testutil.PriceCatalog()
	newData.Versions[1].Models["alpha-1"] = domain.ModelPrice{
		Currency: "USD", InputPer1K: 5, OutputPer1K: 18, CacheReadPer1K: 2, CacheWritePer1K: 6,
	}
	newCatalog, err := pricing.New(newData)
	if err != nil {
		t.Fatal(err)
	}
	affected := pricing.Affected(oldCatalog, newCatalog)
	if len(affected) != 1 {
		t.Fatalf("expected one affected interval, got %+v", affected)
	}
	if affected[0].From.Format("2006-01-02") != "2026-02-01" {
		t.Fatalf("January must not be affected: %+v", affected[0])
	}
}

func TestVersionSelectionAndGap(t *testing.T) {
	catalog, err := pricing.New(testutil.PriceCatalog())
	if err != nil {
		t.Fatal(err)
	}
	jan, version, err := catalog.Model("alpha-1", testutil.At("2026-01-15T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if version.ID != "pv-01" || jan.InputPer1K != 3 {
		t.Fatalf("wrong January version: %s %+v", version.ID, jan)
	}
	feb, version, err := catalog.Model("alpha-1", testutil.At("2026-02-15T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if version.ID != "pv-02" || feb.InputPer1K != 4 {
		t.Fatalf("wrong February version: %s %+v", version.ID, feb)
	}
	if _, _, err := catalog.Model("alpha-1", testutil.At("2025-12-15T00:00:00Z")); err == nil {
		t.Fatal("price lookup in an uncovered interval should fail")
	}
}
