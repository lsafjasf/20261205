package slo

import "testing"

func TestWindowSampleLimit(t *testing.T) {
	window := NewWindow(3, 120)
	base := int64(1_000_000)
	for i := int64(1); i <= 5; i++ {
		window.Add(Sample{ID: i, AtUnixMs: base + i})
	}
	active := window.Active(base + 5)
	if len(active) != 3 {
		t.Fatalf("retained %d samples, want 3", len(active))
	}
	if active[0].ID != 3 || active[2].ID != 5 {
		t.Fatalf("oldest samples were not evicted: %+v", active)
	}
}

func TestWindowTimeEviction(t *testing.T) {
	window := NewWindow(60, 10)
	window.Add(Sample{ID: 1, AtUnixMs: 500})
	window.Add(Sample{ID: 2, AtUnixMs: 5000})
	window.Add(Sample{ID: 3, AtUnixMs: 11_000})

	active := window.Active(11_000)
	if len(active) != 2 {
		t.Fatalf("active count = %d, want 2", len(active))
	}
	if active[0].ID != 2 || active[1].ID != 3 {
		t.Fatalf("unexpected active samples: %+v", active)
	}
}

func TestWindowCount(t *testing.T) {
	window := NewWindow(60, 10)
	window.Add(Sample{ID: 1, AtUnixMs: 1000})
	if got := window.Count(1000); got != 1 {
		t.Fatalf("count = %d, want 1", got)
	}
	if got := window.Count(12_000); got != 0 {
		t.Fatalf("expired count = %d, want 0", got)
	}
}
