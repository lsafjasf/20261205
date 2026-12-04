package app

import (
	"os"
	"path/filepath"
	"testing"

	"sloagent/internal/archive"
	"sloagent/internal/slo"
)

const fixtureArchive = `{
  "schemaVersion": 1,
  "updatedAt": "0001-01-01T00:00:00Z",
  "protection": {
    "minSamples": 5,
    "windowSampleLimit": 10,
    "windowDurationSeconds": 120,
    "autoDegradeEnabled": true,
    "cooldownSeconds": 300
  },
  "thresholds": [
    {
      "featureType": "chat",
      "contextBucket": "small",
      "percentile": 95,
      "totalP95Ms": 160,
      "stages": [
        {"stage": "queue", "targetP95Ms": 30},
        {"stage": "inference", "targetP95Ms": 90},
        {"stage": "stream", "targetP95Ms": 40}
      ]
    },
    {
      "featureType": "code",
      "contextBucket": "large",
      "percentile": 95,
      "totalP95Ms": 1580,
      "stages": [
        {"stage": "queue", "targetP95Ms": 180},
        {"stage": "inference", "targetP95Ms": 1100},
        {"stage": "stream", "targetP95Ms": 300}
      ]
    }
  ],
  "sampleWindows": [],
  "autoDegradationRecords": []
}
`

func writeFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "slo_archive.json")
	if err := os.WriteFile(path, []byte(fixtureArchive), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunDemoArchivesWindowsAndRecords(t *testing.T) {
	path := writeFixture(t)
	result, err := RunDemo(RunConfig{
		ArchivePath:   path,
		BreachBucket:  "code/large",
		HealthyPerAll: 5,
		BreachExtra:   3,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.DegradedKeys) != 1 || result.DegradedKeys[0] != "code/large" {
		t.Fatalf("degraded keys = %v, want [code/large]", result.DegradedKeys)
	}
	if len(result.SuppressedKeys) != 0 {
		t.Fatalf("all buckets have enough samples, suppressed = %v", result.SuppressedKeys)
	}

	arc, err := archive.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(arc.SampleWindows) != 2 {
		t.Fatalf("window entries = %d, want 2", len(arc.SampleWindows))
	}
	for _, entry := range arc.SampleWindows {
		if !entry.Sufficient {
			t.Fatalf("window %s should be sufficient", entry.WindowKey)
		}
		if entry.WindowKey == "code/large" && entry.Retained != 8 {
			t.Fatalf("code/large retained = %d, want 8", entry.Retained)
		}
		if len(entry.Samples) != entry.Retained {
			t.Fatalf("window %s samples not retained", entry.WindowKey)
		}
	}

	var degraded *slo.DegradationRecord
	for i := range arc.AutoDegradationRecords {
		if arc.AutoDegradationRecords[i].Action == slo.ActionDegraded {
			degraded = &arc.AutoDegradationRecords[i]
		}
	}
	if degraded == nil {
		t.Fatal("auto-degradation record not archived")
	}
	if !degraded.TotalBreach || len(degraded.BreachedStages) != 3 {
		t.Fatalf("degradation record missing breach details: %+v", degraded)
	}
}

func TestRunDemoSuppressionIsArchived(t *testing.T) {
	path := writeFixture(t)
	result, err := RunDemo(RunConfig{
		ArchivePath:   path,
		BreachBucket:  "code/large",
		HealthyPerAll: 1,
		BreachExtra:   1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.SuppressedKeys) != 2 {
		t.Fatalf("suppressed keys = %v, want both buckets", result.SuppressedKeys)
	}
	if len(result.DegradedKeys) != 0 {
		t.Fatalf("no degradation allowed below min samples, got %v", result.DegradedKeys)
	}

	arc, err := archive.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range arc.AutoDegradationRecords {
		if record.Degraded {
			t.Fatalf("insufficient samples must never degrade: %+v", record)
		}
		if record.Action != slo.ActionSuppressed {
			t.Fatalf("action = %s, want %s", record.Action, slo.ActionSuppressed)
		}
	}
	if len(arc.AutoDegradationRecords) != 2 {
		t.Fatalf("records = %d, want 2 suppression records", len(arc.AutoDegradationRecords))
	}
}
