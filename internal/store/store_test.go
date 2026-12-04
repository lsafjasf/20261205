package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"attachment-shield/internal/model"
)

func TestStorePersistsConclusionQuarantineAndReview(t *testing.T) {
	base := t.TempDir()
	scanStore, err := Open(base)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	id := "att_test_001"
	absolute, relative, err := scanStore.SaveQuarantine(id, "../report.pdf", []byte("isolated bytes"))
	if err != nil {
		t.Fatalf("save quarantine: %v", err)
	}
	if !strings.Contains(relative, "quarantine") || strings.Contains(relative, "..") {
		t.Fatalf("unsafe relative quarantine path: %q", relative)
	}
	if _, err := os.Stat(absolute); err != nil {
		t.Fatalf("quarantined file missing: %v", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("quarantine mode = %o, want 600", info.Mode().Perm())
	}

	record := model.AttachmentRecord{
		ID:              id,
		OriginalName:    "report.pdf",
		QuarantinePath:  absolute,
		QuarantineRel:   relative,
		Conclusion:      model.ConclusionBlocked,
		RiskLevel:       model.RiskHigh,
		ContextEligible: false,
		Findings:        []model.Finding{{Code: "file_type_mismatch", Blocking: true}},
		Review:          model.ReviewState{Status: model.ReviewNotRequested},
		CreatedAt:       time.Now().UTC(),
	}
	if err := scanStore.Add(record); err != nil {
		t.Fatalf("add record: %v", err)
	}
	updated, err := scanStore.UpdateReview(id, model.ReviewRequested, "please verify", time.Now().UTC())
	if err != nil {
		t.Fatalf("update review: %v", err)
	}
	if updated.Review.Status != model.ReviewRequested || updated.Review.Note != "please verify" {
		t.Fatalf("review = %+v", updated.Review)
	}

	raw, err := os.ReadFile(scanStore.DataPath())
	if err != nil {
		t.Fatalf("read JSON: %v", err)
	}
	jsonText := string(raw)
	for _, expected := range []string{`"conclusion": "blocked"`, `"quarantine_path":`, `"status": "requested"`, `"note": "please verify"`} {
		if !strings.Contains(jsonText, expected) {
			t.Fatalf("JSON missing %s:\n%s", expected, jsonText)
		}
	}

	reopened, err := Open(base)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	loaded, ok := reopened.Get(id)
	if !ok {
		t.Fatal("record not restored from JSON")
	}
	if loaded.Conclusion != model.ConclusionBlocked || loaded.QuarantinePath != absolute {
		t.Fatalf("loaded record = %+v", loaded)
	}
	if loaded.Review.Status != model.ReviewRequested {
		t.Fatalf("loaded review = %+v", loaded.Review)
	}
}

func TestStoreRejectsDuplicateIDs(t *testing.T) {
	scanStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record := model.AttachmentRecord{ID: "att_duplicate", Findings: []model.Finding{}}
	if err := scanStore.Add(record); err != nil {
		t.Fatal(err)
	}
	if err := scanStore.Add(record); err == nil {
		t.Fatal("duplicate record ID was accepted")
	}
}

func TestQuarantinePathSanitizesUnsafeExtension(t *testing.T) {
	scanStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	absolute, relative, err := scanStore.SaveQuarantine("att_unsafe", "report.pdf/../../evil", []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(relative, "..") || strings.Contains(absolute, "..") {
		t.Fatalf("unsafe quarantine path: absolute=%q relative=%q", absolute, relative)
	}
	if !strings.HasSuffix(absolute, "att_unsafe.quarantine") {
		t.Fatalf("unexpected quarantine path: %q", absolute)
	}
}

func TestOpenRejectsCorruptJSON(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "records.json"), []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(base); err == nil {
		t.Fatal("corrupt records.json was accepted")
	}
}
