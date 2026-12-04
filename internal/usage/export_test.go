package usage

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExportBindsCaliberAndPreservesOldFiles(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	nov := testCaliber("caliber-2026-11", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	dec := testCaliber("caliber-2026-12", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	events := []Event{
		event("tenant_alpha", "nov-1", "chat", "m1", time.Date(2026, 11, 10, 10, 0, 0, 0, loc), 4, 4000, 800, 1200, 50000),
	}
	current := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	store := newFixtureStore(t, func() time.Time { return current }, events, nil, []CaliberVersion{nov, dec})
	period := Period{From: "2026-11-01", To: "2026-11-30", Timezone: "Asia/Shanghai"}

	first, err := store.CreateExport(ExportRequest{
		TenantID: "tenant_alpha",
		Period:   period,
		Filters:  Filters{Function: "all", Model: "all"},
		Kind:     KindStandard,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.CaliberVersion != nov.Version {
		t.Fatalf("expected %s, got %s", nov.Version, first.CaliberVersion)
	}
	oldJSON := mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(first.JSONFile)))
	oldCSV := mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(first.CSVFile)))
	if !bytes.Contains(oldJSON, []byte(caliber2026Nov)) {
		t.Fatalf("first export did not freeze Nov caliber: %s", oldJSON)
	}

	current = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	second, err := store.CreateExport(ExportRequest{
		TenantID: "tenant_alpha",
		Period:   period,
		Filters:  Filters{Function: "all", Model: "all"},
		Kind:     KindStandard,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != first.Version+1 {
		t.Fatalf("expected version %d, got %d", first.Version+1, second.Version)
	}
	if second.CaliberVersion != dec.Version {
		t.Fatalf("expected %s, got %s", dec.Version, second.CaliberVersion)
	}
	if !bytes.Equal(oldJSON, mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(first.JSONFile)))) {
		t.Fatal("old JSON export was modified or replaced")
	}
	if !bytes.Equal(oldCSV, mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(first.CSVFile)))) {
		t.Fatal("old CSV export was modified or replaced")
	}
	secondCSV := string(mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(second.CSVFile))))
	if !strings.Contains(secondCSV, "# 生成时点: ") ||
		!strings.Contains(secondCSV, "# 口径版本: "+dec.Version) ||
		!strings.Contains(secondCSV, "# 口径绑定时点: ") {
		t.Fatalf("CSV missing generation or caliber metadata:\n%s", secondCSV)
	}
}

const caliber2026Nov = `"version": "caliber-2026-11"`

func TestLateDataCreatesSupplementWithoutReplacingBase(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	dec := testCaliber("caliber-2026-12", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	events := []Event{
		event("tenant_alpha", "on-time-1", "chat", "m1", time.Date(2026, 12, 1, 9, 0, 0, 0, loc), 10, 2000, 400, 500, 30000),
	}
	current := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store := newFixtureStore(t, func() time.Time { return current }, events, nil, []CaliberVersion{dec})
	period := Period{From: "2026-12-01", To: "2026-12-05", Timezone: "Asia/Shanghai"}
	base, err := store.CreateExport(ExportRequest{
		TenantID: "tenant_alpha",
		Period:   period,
		Filters:  Filters{Function: "all", Model: "all"},
		Kind:     KindStandard,
	})
	if err != nil {
		t.Fatal(err)
	}
	baseJSON := mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(base.JSONFile)))
	baseCSV := mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(base.CSVFile)))

	current = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	late := event("tenant_alpha", "late-1", "chat", "m1", time.Date(2026, 12, 1, 11, 0, 0, 0, loc), 14, 2800, 600, 800, 40000)
	late.ReceivedAt = time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	if _, err := store.AddLateEvent(late); err != nil {
		t.Fatal(err)
	}
	snapshot := store.Snapshot("tenant_alpha")
	if pending := PendingLateEvents(snapshot, period, Filters{Function: "all", Model: "all"}, current); len(pending) != 1 {
		t.Fatalf("expected one pending late event, got %d", len(pending))
	}

	supplement, err := store.CreateExport(ExportRequest{
		TenantID: "tenant_alpha",
		Period:   period,
		Filters:  Filters{Function: "all", Model: "all"},
		Kind:     "auto",
	})
	if err != nil {
		t.Fatal(err)
	}
	if supplement.Kind != KindSupplement || supplement.BaseExportID != base.ID {
		t.Fatalf("unexpected supplement metadata: %+v", supplement)
	}
	if supplement.Version != 2 || supplement.LateEventCount != 1 || supplement.EventCount != 1 {
		t.Fatalf("unexpected supplement counts: %+v", supplement)
	}
	if supplement.Summary.Calls != 14 || supplement.Summary.TotalTokens != 3400 {
		t.Fatalf("supplement should contain only the late delta: %+v", supplement.Summary)
	}
	if !bytes.Equal(baseJSON, mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(base.JSONFile)))) {
		t.Fatal("base JSON was changed when supplement was generated")
	}
	if !bytes.Equal(baseCSV, mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(base.CSVFile)))) {
		t.Fatal("base CSV was changed when supplement was generated")
	}
	var doc ExportDocument
	if err := json.Unmarshal(mustReadFile(t, filepath.Join(store.root, filepath.FromSlash(supplement.JSONFile))), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.BaseExportID != base.ID || doc.LateData.EventCount != 1 ||
		doc.Caliber.BoundAt.IsZero() || doc.GeneratedAt.IsZero() {
		t.Fatalf("supplement document missing binding metadata: %+v", doc)
	}
	var index ExportIndexFile
	if err := json.Unmarshal(mustReadFile(t, filepath.Join(store.root, "exports", "index.json")), &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Exports) != 2 {
		t.Fatalf("expected two immutable exports in index, got %d", len(index.Exports))
	}
	if pending := PendingLateEvents(store.Snapshot("tenant_alpha"), period, Filters{Function: "all", Model: "all"}, current); len(pending) != 0 {
		t.Fatalf("late event should be consumed after supplement, got %d pending", len(pending))
	}
}
