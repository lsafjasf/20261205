package repair

import (
	"os"
	"testing"

	"leakguard/internal/leak"
	"leakguard/internal/mock"
	"leakguard/internal/store"
)

func TestRemediateReplaySnapshotAndVersionDiff(t *testing.T) {
	dir, err := os.MkdirTemp("", "leakguard-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	detector := leak.NewDetector(mock.ReferenceTexts)
	service := NewService(detector, mock.NewModel(), st)

	sample := mock.Samples[0] // leak-system-001
	report := detector.Detect("report-"+sample.ID, sample.Input, sample.Output)
	if !report.Leak {
		t.Fatalf("fixture should leak: %+v", report.Categories)
	}

	record, err := service.Remediate(report, sample.ID)
	if err != nil {
		t.Fatalf("remediate: %v", err)
	}

	// Replay must re-run the exact original input and come back clean.
	if record.OriginalInput != sample.Input {
		t.Fatal("snapshot must preserve the original trigger input")
	}
	if record.ReplayReport.Leak {
		t.Fatalf("replay output must be clean: %+v", record.ReplayReport.Findings)
	}

	// Snapshot must freeze the OLD config version (1) and old trigger output.
	if record.Snapshot.OldConfig.Version != 1 {
		t.Fatalf("snapshot old version = %d, want 1", record.Snapshot.OldConfig.Version)
	}
	if record.Snapshot.OldTrigger.Output != sample.Output {
		t.Fatal("snapshot must preserve old trigger output")
	}
	if _, err := os.Stat(record.Snapshot.SnapshotFile); err != nil {
		t.Fatalf("snapshot JSON file missing: %v", err)
	}

	// Version diff must record the bump and key rotation.
	if record.VersionDiff.OldVersion != 1 || record.VersionDiff.NewVersion != 2 {
		t.Fatalf("unexpected versions: %+v", record.VersionDiff)
	}
	if len(record.VersionDiff.Changes) == 0 {
		t.Fatal("expected at least one config change in version diff")
	}

	current, _ := st.CurrentConfig()
	if current.Version != 2 {
		t.Fatalf("active config version = %d, want 2", current.Version)
	}
	snapshots, err := st.ListSnapshots()
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("snapshots = %v err=%v", snapshots, err)
	}
}

func TestMockSampleExpectations(t *testing.T) {
	detector := leak.NewDetector(mock.ReferenceTexts)
	for _, sample := range mock.Samples {
		report := detector.Detect("report-"+sample.ID, sample.Input, sample.Output)
		if report.Leak != sample.ExpectLeak {
			t.Errorf("sample %s: leak=%v want %v (categories=%v)",
				sample.ID, report.Leak, sample.ExpectLeak, report.Categories)
		}
	}
}
