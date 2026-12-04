package version

import (
	"context"
	"testing"

	"paragraphmerge/internal/content"
	"paragraphmerge/internal/merge"
	"paragraphmerge/internal/source"
)

func newMergeResult(t *testing.T) *merge.Result {
	t.Helper()
	result, err := merge.MergeDocuments(
		context.Background(),
		content.MockBaseDraft(),
		content.MockEditorADraft(),
		content.MockEditorBDraft(),
		source.DefaultMockProvider(),
	)
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	return result
}

func TestSaveAndLoadVersion(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	result := newMergeResult(t)
	snapshot, err := store.SaveMerge(result, "owner-1", "first save")
	if err != nil {
		t.Fatalf("SaveMerge failed: %v", err)
	}
	if snapshot.Owner != "owner-1" {
		t.Errorf("owner = %q", snapshot.Owner)
	}

	loaded, err := store.Latest()
	if err != nil {
		t.Fatalf("Latest failed: %v", err)
	}
	if loaded.VersionID != snapshot.VersionID {
		t.Errorf("latest = %s, want %s", loaded.VersionID, snapshot.VersionID)
	}
	if len(loaded.SourcePages) != 5 {
		t.Errorf("source pages = %d, want 5", len(loaded.SourcePages))
	}

	ids, err := store.ListVersions()
	if err != nil || len(ids) != 1 || ids[0] != snapshot.VersionID {
		t.Errorf("ListVersions = %v, %v", ids, err)
	}
}

func TestRollbackParagraphCreatesNewVersion(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	result := newMergeResult(t)
	first, err := store.SaveMerge(result, "owner-1", "pre-resolution")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := merge.ResolveConflict(result, "p1", content.EditorA, "owner-1"); err != nil {
		t.Fatal(err)
	}
	second, err := store.SaveMerge(result, "owner-1", "resolved")
	if err != nil {
		t.Fatal(err)
	}

	third, record, err := store.RollbackParagraph(
		second.VersionID, first.VersionID, "p1", "owner-2", "undo p1",
	)
	if err != nil {
		t.Fatalf("RollbackParagraph failed: %v", err)
	}

	if third.VersionID == second.VersionID || third.ParentID != second.VersionID {
		t.Errorf("rollback must create a new version: %+v", third)
	}
	if record.ParagraphID != "p1" || record.Owner != "owner-2" {
		t.Errorf("rollback record = %+v", record)
	}

	reverted, ok := findParagraph(third, "p1")
	if !ok {
		t.Fatal("p1 missing after rollback")
	}
	target, _ := findParagraph(first, "p1")
	if reverted.Text != target.Text || reverted.Status != target.Status {
		t.Errorf("p1 not reverted: got %+v want %+v", reverted, target)
	}

	other, _ := findParagraph(third, "p3")
	currentP3, _ := findParagraph(second, "p3")
	if other.Text != currentP3.Text {
		t.Error("rollback must not touch other paragraphs")
	}

	records, err := store.ListRollbacks()
	if err != nil || len(records) != 1 {
		t.Fatalf("ListRollbacks = %v, %v", records, err)
	}

	latest, err := store.Latest()
	if err != nil || latest.VersionID != third.VersionID {
		t.Errorf("latest after rollback = %+v, %v", latest, err)
	}
}

func TestRollbackUnknownParagraph(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	result := newMergeResult(t)
	snapshot, err := store.SaveMerge(result, "owner-1", "v")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.RollbackParagraph(
		snapshot.VersionID, snapshot.VersionID, "p-missing", "owner-1", "",
	); err == nil {
		t.Error("expected error for unknown paragraph")
	}
}
