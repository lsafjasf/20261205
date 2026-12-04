package mock_test

import (
	"reflect"
	"testing"

	"usageforecast/internal/mock"
)

func TestGenerateHistoryDeterministicAndComplete(t *testing.T) {
	h1 := mock.GenerateHistory(42)
	h2 := mock.GenerateHistory(42)
	if !reflect.DeepEqual(h1, h2) {
		t.Fatal("same seed must produce byte-for-byte identical history (including tool-kind maps)")
	}
	if len(h1.Samples) != mock.HistoryDays {
		t.Fatalf("history days = %d, want %d", len(h1.Samples), mock.HistoryDays)
	}
	wantSlices := len(h1.Catalog.Features) * len(mock.Models()) * len(h1.Catalog.ContextTiers)
	if got := len(h1.Samples[0].Slices); got != wantSlices {
		t.Fatalf("slices per day = %d, want %d", got, wantSlices)
	}
	if h1.AsOf != "2026-12-04" {
		t.Fatalf("AsOf = %q", h1.AsOf)
	}
	for i := range h1.Samples {
		if h1.Samples[i].Date != h2.Samples[i].Date {
			t.Fatalf("date mismatch at %d", i)
		}
		for j := range h1.Samples[i].Slices {
			a := h1.Samples[i].Slices[j]
			b := h2.Samples[i].Slices[j]
			if a.Requests != b.Requests || a.OutputTokens != b.OutputTokens ||
				a.CacheReadTokens != b.CacheReadTokens {
				t.Fatalf("non-deterministic sample at day %d slice %s", i, a.Key.Key())
			}
			if a.Requests < 0 || a.UncachedInputTokens < 0 || a.OutputTokens < 0 {
				t.Fatalf("negative volume for %s", a.Key.Key())
			}
		}
	}
}

func TestGenerateActualsCoversCube(t *testing.T) {
	a := mock.GenerateActuals(7)
	if a.CycleID != "2026-11" {
		t.Fatalf("cycle id = %q", a.CycleID)
	}
	want := len(mock.Catalog().Features) * len(mock.Models()) * len(mock.Catalog().ContextTiers)
	if len(a.Records) != want {
		t.Fatalf("actual records = %d, want %d", len(a.Records), want)
	}
	for _, r := range a.Records {
		if len(r.ToolCalls) != 3 {
			t.Fatalf("tool kinds = %d for %s, want 3", len(r.ToolCalls), r.Key.Key())
		}
		if r.Requests <= 0 {
			t.Fatalf("actual requests not positive for %s", r.Key.Key())
		}
	}
}

func TestTrafficScenariosFromMock(t *testing.T) {
	h := mock.GenerateHistory(1)
	scenarios, cv := mock.TrafficScenarios(h, 1)
	if len(scenarios) < 5 {
		t.Fatalf("scenarios = %d", len(scenarios))
	}
	if cv <= 0 || cv > 1 {
		t.Fatalf("CV out of range: %.4f", cv)
	}
	hasBaseline, hasShock := false, false
	for _, s := range scenarios {
		if s.ID == "baseline" && s.Multiplier == 1 {
			hasBaseline = true
		}
		if s.Kind == "shock" {
			hasShock = true
			if s.Multiplier <= 0 || s.Multiplier > 1.3 {
				t.Fatalf("shock multiplier implausible: %.3f", s.Multiplier)
			}
		}
		if s.Multiplier != 1+s.TrafficDeltaPct/100 {
			t.Fatalf("scenario %s multiplier inconsistent", s.ID)
		}
	}
	if !hasBaseline || !hasShock {
		t.Fatalf("missing baseline=%v shock=%v", hasBaseline, hasShock)
	}
}
