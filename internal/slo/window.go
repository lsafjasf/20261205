package slo

import "sync"

// Window is a per-bucket sliding sample window bounded by both a sample
// count limit and a time duration. It is safe for concurrent use.
type Window struct {
	mu        sync.Mutex
	samples   []Sample
	limit     int
	maxAgeMs  int64
	lastEvict int
}

func NewWindow(limit int, windowDurationSeconds int) *Window {
	return &Window{
		samples:  make([]Sample, 0, limit),
		limit:    limit,
		maxAgeMs: int64(windowDurationSeconds) * 1000,
	}
}

func (w *Window) Add(s Sample) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.samples = append(w.samples, s)
	if len(w.samples) > w.limit {
		drop := len(w.samples) - w.limit
		w.samples = append([]Sample(nil), w.samples[drop:]...)
	}
}

// Active returns samples still inside the time window relative to nowMs.
func (w *Window) Active(nowMs int64) []Sample {
	w.mu.Lock()
	defer w.mu.Unlock()

	cutoff := nowMs - w.maxAgeMs
	kept := make([]Sample, 0, len(w.samples))
	for _, s := range w.samples {
		if s.AtUnixMs >= cutoff {
			kept = append(kept, s)
		}
	}
	w.samples = kept
	return append([]Sample(nil), kept...)
}

func (w *Window) Count(nowMs int64) int {
	return len(w.Active(nowMs))
}
