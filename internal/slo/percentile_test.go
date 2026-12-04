package slo

import "testing"

func TestPercentileMsNearestRank(t *testing.T) {
	values := []int64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	got, ok := PercentileMs(values, 95)
	if !ok {
		t.Fatal("expected a result")
	}
	// ceil(0.95 * 10) = 10th rank -> 100
	if got != 100 {
		t.Fatalf("got %d, want 100", got)
	}

	got, ok = PercentileMs(values, 50)
	if !ok || got != 50 {
		t.Fatalf("p50 = %d (ok=%v), want 50", got, ok)
	}
}

func TestPercentileMsEmpty(t *testing.T) {
	if _, ok := PercentileMs(nil, 95); ok {
		t.Fatal("empty input must report no result")
	}
}

func TestPercentileMsDoesNotMutateInput(t *testing.T) {
	values := []int64{3, 1, 2}
	_, _ = PercentileMs(values, 95)
	if values[0] != 3 || values[1] != 1 || values[2] != 2 {
		t.Fatalf("input slice was mutated: %v", values)
	}
}
