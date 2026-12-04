package degrade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestArchiveContainsCurrentLevelAndUserImpact(t *testing.T) {
	now := time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC)
	engine := NewEngine(DefaultPolicy(), now)
	for i := 0; i < 10; i++ {
		now = now.Add(5 * time.Second)
		engine.Evaluate(severeObservation(now), now)
	}

	path := filepath.Join(t.TempDir(), "status-archive.json")
	if err := WriteArchive(path, engine.Snapshot(now)); err != nil {
		t.Fatalf("WriteArchive() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	var record ArchiveRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("archive is not valid JSON: %v", err)
	}
	if record.Current.Level != LevelReadOnly {
		t.Fatalf("archived level = %d, want %d", record.Current.Level, LevelReadOnly)
	}
	if record.Current.Name != "只读结果" {
		t.Fatalf("archived stage = %q, want 只读结果", record.Current.Name)
	}
	if record.Current.UserImpact != StageFor(LevelReadOnly).UserImpact {
		t.Fatalf("archived user impact = %q", record.Current.UserImpact)
	}
	if !record.Recovery.Reverse {
		t.Fatal("archive does not declare reverse recovery")
	}
}
