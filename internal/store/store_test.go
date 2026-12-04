package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"capacityplanner/internal/domain"
)

func TestForecastAndLocksAreIndependent(t *testing.T) {
	dir := t.TempDir()
	forecastDoc := domain.ForecastDocument{
		GeneratedAt: time.Now().UTC(),
		Horizon:     6,
		Bucket:      time.Hour,
		Series:      []domain.SeriesForecast{{Metric: domain.MetricRequests, Period: 24}},
	}
	locks := []domain.LockedCapacity{{
		ID: "lock-x", Model: "m",
		Start: time.Now(), End: time.Now().Add(time.Hour),
		RPM: 100, TPM: 200, Concurrency: 3,
	}}

	if err := SaveForecast(dir, forecastDoc); err != nil {
		t.Fatal(err)
	}
	if err := SaveLocks(dir, locks); err != nil {
		t.Fatal(err)
	}

	// 重新保存预测不得影响锁定文件。
	forecastDoc.Horizon = 9
	if err := SaveForecast(dir, forecastDoc); err != nil {
		t.Fatal(err)
	}
	gotLocks, err := LoadLocks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotLocks) != 1 || gotLocks[0].ID != "lock-x" {
		t.Fatalf("locks mutated by forecast save: %+v", gotLocks)
	}
	gotForecast, err := LoadForecast(dir)
	if err != nil || gotForecast.Horizon != 9 {
		t.Fatalf("forecast reload failed: %+v err=%v", gotForecast, err)
	}
}

func TestLoadLocksMissingReturnsEmpty(t *testing.T) {
	locks, err := LoadLocks(t.TempDir())
	if err != nil || len(locks) != 0 {
		t.Fatalf("expected empty locks, got %v err=%v", locks, err)
	}
}

func TestSnapshotCopiesFiles(t *testing.T) {
	dir := t.TempDir()
	if err := SaveLocks(dir, []domain.LockedCapacity{{ID: "s1"}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveForecast(dir, domain.ForecastDocument{Horizon: 2}); err != nil {
		t.Fatal(err)
	}
	plan := domain.PlanDocument{Model: "m", Horizon: 2}
	snapDir, err := Snapshot(dir, "20261205T000000Z", "plan.json", plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{ForecastFile, LockFile, "plan.json"} {
		if _, err := os.Stat(filepath.Join(snapDir, name)); err != nil {
			t.Fatalf("snapshot missing %s: %v", name, err)
		}
	}
}
