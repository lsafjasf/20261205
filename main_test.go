package main

import (
	"os"
	"path/filepath"
	"testing"

	"usageforecast/internal/store"
	"usageforecast/internal/verify"
)

// TestRunEndToEnd exercises the one-click demo orchestration in a temp data
// directory using the shipped config files, then validates the produced
// result with the standard-library verifier.
func TestRunEndToEnd(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := cmdRun([]string{"-dir", dir, "-config", filepath.Join(root, "config"), "-seed", "42"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	for _, rel := range []string{
		store.ResultFile,
		store.HistoryFile,
		store.DeviationsFile,
		store.CorrectionsFile,
		store.PriceVersionsFile,
		store.TrafficVersionsFile,
		store.PageFile,
		filepath.Join(store.ResultsDir, "2026-11.forecast.json"),
		filepath.Join(store.ActualsDir, "2026-11.json"),
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("expected artifact %s: %v", rel, err)
		}
	}
	res, err := store.LoadResult(dir)
	if err != nil {
		t.Fatal(err)
	}
	report, err := verify.Check(res)
	if err != nil {
		t.Fatalf("verify after run: %v", err)
	}
	if report.Slices != 48 {
		t.Fatalf("slices = %d", report.Slices)
	}
	if res.PriceVersion != "pv-20261205-002" {
		t.Fatalf("result price version = %s", res.PriceVersion)
	}
	if res.Reconciliation == nil || res.Reconciliation.BackfillCount != 1 {
		t.Fatalf("reconciliation summary missing: %+v", res.Reconciliation)
	}
}

func TestPriceAndTrafficAdjustCommands(t *testing.T) {
	root, _ := os.Getwd()
	dir := t.TempDir()
	cfg := filepath.Join(root, "config")
	if err := cmdMock([]string{"-dir", dir, "-config", cfg}); err != nil {
		t.Fatal(err)
	}
	// Adjust traffic via CLI and confirm version log + forecast picks it up.
	if err := cmdTraffic([]string{"adjust", "-dir", dir, "-scope", "feature:chat", "-factor", "1.25", "-operator", "tester", "-reason", "unit test"}); err != nil {
		t.Fatal(err)
	}
	log, err := store.LoadTrafficLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range log.Adjustments {
		if a.Scope == "feature:chat" && a.Factor == 1.25 {
			found = true
		}
	}
	if !found {
		t.Fatalf("traffic adjustment not versioned: %+v", log.Adjustments)
	}
	if err := cmdForecast([]string{"-dir", dir, "-config", cfg}); err != nil {
		t.Fatalf("cmdForecast: %v", err)
	}
	res, err := store.LoadResult(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verify.Check(res); err != nil {
		t.Fatalf("verify: %v", err)
	}
}
