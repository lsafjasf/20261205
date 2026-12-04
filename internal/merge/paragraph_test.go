package merge

import (
	"context"
	"testing"

	"paragraphmerge/internal/content"
	"paragraphmerge/internal/source"
)

func TestDeleteEditConflict(t *testing.T) {
	base := content.Draft{
		EditorID:   "ai",
		DocumentID: "doc-del",
		Paragraphs: []content.Paragraph{
			{ID: "p1", Text: "原始文本"},
			{ID: "p2", Text: "保留段落"},
		},
	}
	draftA := content.Draft{
		EditorID: content.EditorA,
		Paragraphs: []content.Paragraph{
			{ID: "p2", Text: "保留段落"},
		},
	}
	draftB := content.Draft{
		EditorID: content.EditorB,
		Paragraphs: []content.Paragraph{
			{ID: "p1", Text: "编辑者 B 修改后的文本"},
			{ID: "p2", Text: "保留段落"},
		},
	}

	result, err := MergeDocuments(context.Background(), base, draftA, draftB, source.DefaultMockProvider())
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	p1 := findMerged(t, result, "p1")
	if p1.Status != StatusDeleteConflict || p1.Conflict == nil {
		t.Fatalf("p1 = %+v, want delete conflict", p1)
	}
	if p1.Conflict.Kind != "delete_edit" {
		t.Errorf("conflict kind = %q", p1.Conflict.Kind)
	}
}

func TestIdenticalEditsAutoMerge(t *testing.T) {
	base := content.Draft{
		EditorID:   "ai",
		DocumentID: "doc-same",
		Paragraphs: []content.Paragraph{{ID: "p1", Text: "旧"}},
	}
	edited := content.Draft{
		EditorID:   content.EditorA,
		Paragraphs: []content.Paragraph{{ID: "p1", Text: "双方一致的新文本"}},
	}
	other := edited
	other.EditorID = content.EditorB

	result, err := MergeDocuments(context.Background(), base, edited, other, source.DefaultMockProvider())
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	p1 := findMerged(t, result, "p1")
	if p1.Status != StatusMerged || p1.Conflict != nil {
		t.Fatalf("identical edits should auto-merge, got %+v", p1)
	}
	if len(result.ConflictIDs) != 0 {
		t.Errorf("unexpected conflicts: %v", result.ConflictIDs)
	}
}
