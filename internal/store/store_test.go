package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"usageforecast/internal/domain"
	"usageforecast/internal/store"
)

func TestWriteReadJSONAtomic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "nested", "doc.json")
	if err := store.WriteJSON(p, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	var got map[string]int
	if err := store.ReadJSON(p, &got); err != nil {
		t.Fatal(err)
	}
	if got["a"] != 1 {
		t.Fatalf("got %v", got)
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file should be renamed away, stat err=%v", err)
	}
	if err := store.ReadJSON(filepath.Join(dir, "missing.json"), &got); err != store.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestVersionLogsAppendAndDuplicate(t *testing.T) {
	dir := t.TempDir()
	rec := domain.PriceVersionRecord{Version: "pv-1", Source: "config", Book: domain.PriceBook{Version: "pv-1"}}
	log, err := store.AppendPriceVersion(dir, rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Versions) != 1 {
		t.Fatalf("versions = %d", len(log.Versions))
	}
	if _, err := store.AppendPriceVersion(dir, rec); err == nil {
		t.Fatal("expected duplicate version error")
	}
	tlog, err := store.AppendTrafficAdjustment(dir, domain.TrafficAdjustment{VersionID: "tv-1", Scope: "all", Factor: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(tlog.Adjustments) != 1 {
		t.Fatalf("traffic = %d", len(tlog.Adjustments))
	}
	loaded, err := store.LoadPriceVersions(dir)
	if err != nil || loaded.Versions[0].Version != "pv-1" {
		t.Fatalf("reload failed: %v %+v", err, loaded)
	}
}

func TestResultAndCorrectionsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	res := &domain.Result{RunID: "r1", CycleID: "2026-12"}
	if err := store.SaveResult(dir, res); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadResult(dir)
	if err != nil || got.RunID != "r1" {
		t.Fatalf("result round trip: %v %+v", err, got)
	}
	cs := []domain.Correction{{Key: "k", Factors: map[string]float64{"x": 1.1}}}
	if err := store.SaveCorrections(dir, cs); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadCorrections(dir)
	if err != nil || len(loaded) != 1 || loaded[0].Factors["x"] != 1.1 {
		t.Fatalf("corrections round trip: %v %+v", err, loaded)
	}
}
