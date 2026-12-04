package merge

import (
	"context"
	"testing"

	"paragraphmerge/internal/content"
	"paragraphmerge/internal/source"
)

func TestMergeDocumentsStatuses(t *testing.T) {
	result, err := MergeDocuments(
		context.Background(),
		content.MockBaseDraft(),
		content.MockEditorADraft(),
		content.MockEditorBDraft(),
		source.DefaultMockProvider(),
	)
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}

	wantStatus := map[string]string{
		"p1": StatusSemanticConflict,
		"p2": StatusSemanticConflict,
		"p3": StatusMerged,
		"p4": StatusUnchanged,
		"p5": StatusMerged,
		"p6": StatusAdded,
	}
	for _, paragraph := range result.Paragraphs {
		if got := paragraph.Status; got != wantStatus[paragraph.ID] {
			t.Errorf("paragraph %s status = %q, want %q", paragraph.ID, got, wantStatus[paragraph.ID])
		}
	}

	if len(result.ConflictIDs) != 2 {
		t.Fatalf("ConflictIDs = %v, want 2 conflicts", result.ConflictIDs)
	}

	p1 := findMerged(t, result, "p1")
	if got := len(p1.Citations); got != 3 {
		t.Fatalf("p1 citations = %d, want 3 (both editors + base)", got)
	}

	p6 := findMerged(t, result, "p6")
	if len(p6.Sources) != 1 || p6.Sources[0] != content.EditorB {
		t.Fatalf("p6 sources = %v, want [editor-b]", p6.Sources)
	}

	if len(result.SourcePages) != 5 {
		t.Fatalf("source pages loaded = %d, want 5", len(result.SourcePages))
	}
}

func TestResolveConflictKeepsBothSidesCitations(t *testing.T) {
	result, err := MergeDocuments(
		context.Background(),
		content.MockBaseDraft(),
		content.MockEditorADraft(),
		content.MockEditorBDraft(),
		source.DefaultMockProvider(),
	)
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}

	p1Before := findMerged(t, result, "p1")
	resolved, err := ResolveConflict(result, "p1", content.EditorA, "owner-1")
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}

	if resolved.Text != p1Before.Conflict.EditorAText {
		t.Errorf("resolved text = %q, want editor A text", resolved.Text)
	}
	if len(resolved.Citations) != 3 {
		t.Errorf("citations after resolve = %d, want all 3 retained", len(resolved.Citations))
	}
	keys := map[string]bool{}
	for _, citation := range resolved.Citations {
		keys[citation.CitationID] = true
	}
	for _, id := range []string{"c1", "cA1", "cB1"} {
		if !keys[id] {
			t.Errorf("citation %s missing after accepting editor A", id)
		}
	}
	if !resolved.Resolved || resolved.ResolvedBy != "owner-1" {
		t.Errorf("resolution metadata = %+v", resolved)
	}
	if len(result.ConflictIDs) != 1 || result.ConflictIDs[0] != "p2" {
		t.Errorf("ConflictIDs after resolve = %v, want [p2]", result.ConflictIDs)
	}
}

func TestSimilarity(t *testing.T) {
	if Similarity("相同的句子", "相同的句子") != 1 {
		t.Error("identical text should score 1")
	}
	if score := Similarity("Go 标准库 并发 合并", "Python 第三方库 异步 拆分"); score < 0 || score > 1 {
		t.Errorf("similarity out of range: %f", score)
	}
	if Similarity("", "") != 1 {
		t.Error("two empty texts should score 1")
	}
	if Similarity("非空文本", "") != 0 {
		t.Error("text versus empty should score 0")
	}
}

func TestUnionCitationsDedup(t *testing.T) {
	base := []content.Citation{{CitationID: "c1"}, {CitationID: "c2"}}
	sideA := []content.Citation{{CitationID: "c2"}, {CitationID: "cA"}}
	sideB := []content.Citation{{CitationID: "cB"}}
	merged := UnionCitations(base, sideA, sideB)
	if len(merged) != 4 {
		t.Fatalf("union size = %d, want 4", len(merged))
	}
}

func findMerged(t *testing.T, result *Result, id string) MergedParagraph {
	t.Helper()
	for _, paragraph := range result.Paragraphs {
		if paragraph.ID == id {
			return paragraph
		}
	}
	t.Fatalf("paragraph %s not found", id)
	return MergedParagraph{}
}
