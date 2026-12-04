package billing

import (
	"path/filepath"
	"testing"
)

func TestDefaultSeedsCoverEveryMockVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := OpenStore(path, DefaultPriceRules())
	if err != nil {
		t.Fatal(err)
	}
	rules, err := NewService(store, defaultRegistry(t)).ListPriceRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range DefaultMockTools() {
		for _, version := range tool.Versions {
			for _, at := range []string{"2026-01-02T00:00:00Z", "2026-12-05T00:00:00Z", "2027-01-02T00:00:00Z"} {
				if _, err := ResolvePriceRule(rules, tool.Kind, tool.Name, version.Version, mustParse(at)); err != nil {
					t.Fatalf("%s/%s@%s at %s: %v", tool.Kind, tool.Name, version.Version, at, err)
				}
			}
		}
	}
}

func TestDefaultSeedsApplyScheduledPriceChanges(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "state.json"), DefaultPriceRules())
	if err != nil {
		t.Fatal(err)
	}
	rules, err := NewService(store, defaultRegistry(t)).ListPriceRules()
	if err != nil {
		t.Fatal(err)
	}
	before, err := ResolvePriceRule(rules, ToolKindBuiltin, "summarize", "1.1.0", mustParse("2026-12-05T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if before.PriceFor(ResultSuccess) != 90 {
		t.Fatalf("2026 summarize price = %d, want 90", before.PriceFor(ResultSuccess))
	}
	after, err := ResolvePriceRule(rules, ToolKindBuiltin, "summarize", "1.1.0", mustParse("2027-01-02T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if after.PriceFor(ResultSuccess) != 75 {
		t.Fatalf("2027 summarize price = %d, want 75", after.PriceFor(ResultSuccess))
	}
}
