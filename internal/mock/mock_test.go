package mock

import (
	"testing"
	"time"
)

func TestGenerateDeterministic(t *testing.T) {
	cfg := Config{
		Start:        time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
		Buckets:      336,
		Bucket:       time.Hour,
		Period:       24,
		Seed:         42,
		AnomalyCount: 12,
	}
	first, injected1 := Generate(cfg)
	second, injected2 := Generate(cfg)
	if len(first) != 336 || len(second) != 336 {
		t.Fatalf("unexpected sample counts: %d %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("non-deterministic output at bucket %d", i)
		}
	}
	if len(injected1) != len(injected2) || len(injected1) == 0 {
		t.Fatalf("injected anomaly mismatch: %d vs %d", len(injected1), len(injected2))
	}
}

func TestDifferentSeedsDiverge(t *testing.T) {
	base := Config{
		Start:   time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
		Buckets: 96, Bucket: time.Hour, Period: 24, AnomalyCount: 4,
	}
	a, _ := Generate(base)
	base.Seed = 99
	b, _ := Generate(base)
	same := true
	for i := range a {
		if a[i] != b[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("expected different seeds to produce different samples")
	}
}
