package monitor_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"healthpage/internal/curve"
	"healthpage/internal/monitor"
	"healthpage/internal/probe"
)

// scriptedSequence 构造：2 次健康 → 4 次故障（限流/结构交替）→ 4 次恢复健康。
func scriptedSequence() []probe.Sample {
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	kinds := []probe.Kind{
		probe.KindOK, probe.KindOK,
		probe.KindRateLimited, probe.KindStructural, probe.KindRateLimited, probe.KindStructural,
		probe.KindOK, probe.KindOK, probe.KindOK, probe.KindOK,
	}
	samples := make([]probe.Sample, len(kinds))
	for i, k := range kinds {
		samples[i] = probe.Sample{
			Seq:        int64(i + 1),
			Time:       base.Add(time.Duration(i+1) * time.Second),
			Kind:       k,
			StatusCode: map[probe.Kind]int{probe.KindRateLimited: 429}[k],
			LatencyMS:  120,
			TTFTMS:     map[probe.Kind]float64{probe.KindOK: 150}[k],
		}
		if k == probe.KindStructural {
			samples[i].StatusCode = 200
			samples[i].Detail = "结构错误样例"
		}
	}
	return samples
}

func TestMonitorDetectsIncidentRecoveryAndPersistsCurve(t *testing.T) {
	seq := scriptedSequence()
	curveStore, err := curve.NewStore(filepath.Join(t.TempDir(), "recovery_curve.json"), "test-endpoint", 1000)
	if err != nil {
		t.Fatal(err)
	}

	var gotRecovery *monitor.RecoveryInfo
	m := monitor.New(monitor.Config{
		Tick:          time.Hour, // 测试中手动驱动 Evaluate
		RecentCount:   4,
		FailThreshold: 2,
		OKThreshold:   3,
		Curve:         curveStore,
		OnRecovery: func(info monitor.RecoveryInfo) {
			infoCopy := info
			gotRecovery = &infoCopy
		},
	}, nil)

	idx := 0
	m.SetProbeFunc(func(ctx context.Context, seqNo int64) probe.Sample {
		s := seq[idx]
		idx++
		return s
	})

	for range seq {
		m.Evaluate(context.Background())
	}

	if gotRecovery == nil {
		t.Fatal("expected OnRecovery callback after incident closed")
	}
	if gotRecovery.FailedSamples != 4 {
		t.Fatalf("FailedSamples = %d, want 4", gotRecovery.FailedSamples)
	}
	if d := gotRecovery.RecoverySeconds; d < 3.99 || d > 4.01 {
		t.Fatalf("RecoverySeconds = %.2f, want ~4.0 (first failure t=3s -> first ok t=7s)", d)
	}
	if gotRecovery.FirstFailureSeq != 3 || gotRecovery.FirstSuccessSeq != 7 {
		t.Fatalf("seqs = %d -> %d, want 3 -> 7", gotRecovery.FirstFailureSeq, gotRecovery.FirstSuccessSeq)
	}

	snap := m.Snapshot()
	if snap.Status != monitor.StatusHealthy {
		t.Fatalf("final status = %q, want healthy (okStreak=%d)", snap.Status, snap.OKStreak)
	}
	if snap.IncidentActive {
		t.Fatal("incident should be closed after recovery")
	}
	if snap.Metrics.Samples != 10 {
		t.Fatalf("window samples = %d, want 10", snap.Metrics.Samples)
	}
	if snap.Metrics.Success != 6 { // 2 baseline + 4 recovery
		t.Fatalf("success = %d, want 6", snap.Metrics.Success)
	}
	if snap.Metrics.RateLimited != 2 || snap.Metrics.StructuralError != 2 {
		t.Fatalf("fault counts rl=%d struct=%d, want 2/2", snap.Metrics.RateLimited, snap.Metrics.StructuralError)
	}
	if snap.Metrics.SuccessRate != 0.6 {
		t.Fatalf("success rate = %.2f, want 0.6", snap.Metrics.SuccessRate)
	}
	if snap.Metrics.TTFTP95MS <= 0 {
		t.Fatalf("TTFT p95 should be computed, got %v", snap.Metrics.TTFTP95MS)
	}

	doc := curveStore.Snapshot()
	if len(doc.Points) != len(seq) {
		t.Fatalf("curve points = %d, want %d", len(doc.Points), len(seq))
	}
	if len(doc.Events) != 1 {
		t.Fatalf("curve events = %d, want 1", len(doc.Events))
	}
	if doc.Events[0].RecoverySeconds != 4 {
		t.Fatalf("persisted recovery seconds = %v, want 4", doc.Events[0].RecoverySeconds)
	}
	// 故障段曲线点的 phase 由 PhaseFunc 提供；这里未注入，退化为状态字符串。
	foundOutageLike := false
	for _, p := range doc.Points {
		if p.Health < 0.2 && (p.WindowRateLimited+p.WindowStructural) > 0 {
			foundOutageLike = true
		}
	}
	if !foundOutageLike {
		t.Fatal("expected low-health curve points during fault window")
	}

	structSamples := m.QuerySamples(100, probe.KindStructural, 0)
	if len(structSamples) != 2 {
		t.Fatalf("QuerySamples structural = %d, want 2", len(structSamples))
	}
}

func TestMonitorDegradedOnSingleFailure(t *testing.T) {
	curveStore, err := curve.NewStore(filepath.Join(t.TempDir(), "c.json"), "e", 100)
	if err != nil {
		t.Fatal(err)
	}
	m := monitor.New(monitor.Config{Tick: time.Hour, Curve: curveStore, FailThreshold: 2, OKThreshold: 2}, nil)
	m.SetProbeFunc(func(context.Context, int64) probe.Sample {
		return probe.Sample{Seq: 1, Time: time.Now(), Kind: probe.KindOK, TTFTMS: 100, LatencyMS: 110}
	})
	m.Evaluate(context.Background())
	m.SetProbeFunc(func(context.Context, int64) probe.Sample {
		return probe.Sample{Seq: 2, Time: time.Now(), Kind: probe.KindRateLimited, StatusCode: 429, LatencyMS: 20}
	})
	m.Evaluate(context.Background())
	snap := m.Snapshot()
	if snap.Status != monitor.StatusDegraded {
		t.Fatalf("status after single failure = %q, want degraded", snap.Status)
	}
	if snap.IncidentActive {
		t.Fatal("single failure must not open incident yet")
	}
}
