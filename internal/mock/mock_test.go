package mock

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestModelOutputsAreDeterministic(t *testing.T) {
	first, err := RunModel("model.sentiment", "这次发布很顺利，团队令人满意")
	if err != nil {
		t.Fatalf("sentiment: %v", err)
	}
	second, err := RunModel("model.sentiment", "这次发布很顺利，团队令人满意")
	if err != nil {
		t.Fatalf("sentiment repeat: %v", err)
	}
	if first.Summary != second.Summary {
		t.Fatalf("mock model must be deterministic: %q vs %q", first.Summary, second.Summary)
	}
	if first.Output["label"] != "正面" {
		t.Fatalf("expected positive label, got %v", first.Output)
	}

	summary, err := RunModel("model.summary", "本地 mock 摘要测试文本")
	if err != nil || summary.Output["engine"] != "local-mock-summarizer" {
		t.Fatalf("unexpected summary result: %+v err=%v", summary, err)
	}
}

func TestExportAndPurgeAreLocalAndIrreversible(t *testing.T) {
	workDir := t.TempDir()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

	exported, err := RunAction("action.export", workDir, now)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	fileName, _ := exported.Output["file"].(string)
	if fileName == "" {
		t.Fatalf("export result missing file: %+v", exported.Output)
	}
	if _, err := os.Stat(filepath.Join(workDir, fileName)); err != nil {
		t.Fatalf("report not written: %v", err)
	}

	purged, err := RunAction("action.purge", workDir, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if purged.Output["removed"] != 1 {
		t.Fatalf("expected one removed entry, got %v", purged.Output)
	}
	entries, _ := os.ReadDir(workDir)
	if len(entries) != 0 {
		t.Fatalf("work dir should be empty after purge, got %d entries", len(entries))
	}
}

func TestUnknownHandlersAreRejected(t *testing.T) {
	if _, err := ReadData("nope"); err == nil {
		t.Fatal("unknown data target should error")
	}
	if _, err := RunModel("nope", "x"); err == nil {
		t.Fatal("unknown model target should error")
	}
	if _, err := RunAction("nope", t.TempDir(), time.Now()); err == nil {
		t.Fatal("unknown action target should error")
	}
}
