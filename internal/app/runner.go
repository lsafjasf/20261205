package app

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"sloagent/internal/archive"
	"sloagent/internal/httpui"
	"sloagent/internal/mocklatency"
	"sloagent/internal/slo"
)

type RunConfig struct {
	ArchivePath   string
	BreachBucket  string
	HealthyPerAll int
	BreachExtra   int
}

type RunResult struct {
	Archive        *archive.Archive
	SuppressedKeys []string
	DegradedKeys   []string
	CooldownKeys   []string
	Collector      *slo.Collector
}

// RunDemo executes the local-mock SLO loop and archives windows plus all
// auto-degradation / suppression records to the JSON archive.
func RunDemo(cfg RunConfig) (*RunResult, error) {
	arc, err := archive.Load(cfg.ArchivePath)
	if err != nil {
		return nil, fmt.Errorf("load archive: %w", err)
	}

	collector := slo.NewCollector(arc.Protection, arc.Thresholds)
	gen := mocklatency.NewTimeSeeded()
	now := time.Now()
	var id int64 = 1

	for _, threshold := range arc.Thresholds {
		for i := 0; i < cfg.HealthyPerAll; i++ {
			sample := gen.Healthy(threshold, id, now.Add(time.Duration(i)*time.Millisecond))
			if err := collector.Record(sample); err != nil {
				return nil, err
			}
			id++
		}
	}

	var breachThreshold *slo.Threshold
	for i := range arc.Thresholds {
		if arc.Thresholds[i].Key() == cfg.BreachBucket {
			t := arc.Thresholds[i]
			breachThreshold = &t
			break
		}
	}
	if breachThreshold == nil {
		return nil, fmt.Errorf("breach bucket %q not found in thresholds", cfg.BreachBucket)
	}
	for i := 0; i < cfg.BreachExtra; i++ {
		sample := gen.Breach(*breachThreshold, id, now.Add(time.Duration(cfg.HealthyPerAll+i)*time.Millisecond))
		if err := collector.Record(sample); err != nil {
			return nil, err
		}
		id++
	}

	result := &RunResult{Archive: arc, Collector: collector}
	evaluateTime := time.Now()
	records := collector.EvaluateAll(evaluateTime)
	classifyRecords(records, result)

	arc.UpdatedAt = evaluateTime.UTC().Format(time.RFC3339)
	arc.SampleWindows = buildWindowEntries(collector, arc, evaluateTime)
	arc.AutoDegradationRecords = collector.Records()

	if err := archive.Save(cfg.ArchivePath, arc); err != nil {
		return nil, fmt.Errorf("save archive: %w", err)
	}
	return result, nil
}

func classifyRecords(records []slo.DegradationRecord, result *RunResult) {
	for _, r := range records {
		key := r.FeatureType + "/" + r.ContextBucket
		switch r.Action {
		case slo.ActionDegraded:
			result.DegradedKeys = append(result.DegradedKeys, key)
		case slo.ActionSuppressed:
			result.SuppressedKeys = append(result.SuppressedKeys, key)
		case slo.ActionCooldown:
			result.CooldownKeys = append(result.CooldownKeys, key)
		}
	}
}

func buildWindowEntries(c *slo.Collector, arc *archive.Archive, now time.Time) []archive.WindowEntry {
	snapshot := c.Snapshot(now.UnixMilli())
	entries := make([]archive.WindowEntry, 0, len(arc.Thresholds))
	for _, t := range arc.Thresholds {
		samples := snapshot[t.Key()]
		entry := archive.WindowEntry{
			FeatureType:   t.FeatureType,
			ContextBucket: t.ContextBucket,
			WindowKey:     t.Key(),
			Retained:      len(samples),
			MinSamples:    arc.Protection.MinSamples,
			Sufficient:    len(samples) >= arc.Protection.MinSamples,
			ObservedAt:    now.UTC().Format(time.RFC3339),
			Stages:        buildStageObservations(t, samples),
			Samples:       samples,
		}
		entries = append(entries, entry)
	}
	return entries
}

func buildStageObservations(t slo.Threshold, samples []slo.Sample) []archive.StageObservation {
	out := make([]archive.StageObservation, 0, len(t.Stages))
	for _, stageTarget := range t.Stages {
		values := make([]int64, len(samples))
		for i, sample := range samples {
			values[i], _ = sample.StageMs(stageTarget.Stage)
		}
		observed, ok := slo.PercentileMs(values, slo.Percentile)
		if !ok {
			observed = 0
		}
		out = append(out, archive.StageObservation{
			Stage:      stageTarget.Stage,
			ObservedMs: observed,
			TargetMs:   stageTarget.TargetP95Ms,
			Breach:     observed > stageTarget.TargetP95Ms,
		})
	}
	return out
}

func Serve(ctx context.Context, addr string, collector *slo.Collector, arc *archive.Archive) error {
	server := httpui.NewServer(collector, arc.Thresholds, arc.Protection)
	httpServer := &http.Server{Addr: addr, Handler: server.Routes()}

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		return err
	}
}
