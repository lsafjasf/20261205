package archive

import (
	"path/filepath"
	"testing"

	"sloagent/internal/slo"
)

func TestLoadSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "slo_archive.json")
	original := &Archive{
		SchemaVersion: 1,
		UpdatedAt:     "2026-12-05T00:00:00Z",
		Protection: slo.Protection{
			MinSamples: 30, WindowSampleLimit: 60, WindowDurationSeconds: 120,
			AutoDegradeEnabled: true, CooldownSeconds: 300,
		},
		Thresholds: []slo.Threshold{
			{
				FeatureType: "chat", ContextBucket: "small", Percentile: 95, TotalP95Ms: 160,
				Stages: []slo.StageTarget{{Stage: "queue", TargetP95Ms: 30}},
			},
		},
		SampleWindows: []WindowEntry{
			{WindowKey: "chat/small", Retained: 30, Sufficient: true},
		},
		AutoDegradationRecords: []slo.DegradationRecord{
			{ID: 1, Action: slo.ActionDegraded, Degraded: true, FeatureType: "chat", ContextBucket: "small"},
		},
	}

	if err := Save(path, original); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SchemaVersion != 1 || loaded.Protection.MinSamples != 30 {
		t.Fatalf("protection not preserved: %+v", loaded.Protection)
	}
	if len(loaded.Thresholds) != 1 || loaded.Thresholds[0].Key() != "chat/small" {
		t.Fatalf("thresholds not preserved: %+v", loaded.Thresholds)
	}
	if len(loaded.SampleWindows) != 1 || len(loaded.AutoDegradationRecords) != 1 {
		t.Fatalf("archived windows/records not preserved: %+v", loaded)
	}
}

func TestLoadInitializesEmptySlices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	arc := &Archive{SchemaVersion: 1}
	if err := Save(path, arc); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SampleWindows == nil || loaded.AutoDegradationRecords == nil {
		t.Fatal("empty archive slices must be initialized, not nil")
	}
}
