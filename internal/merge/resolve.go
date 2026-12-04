package merge

import (
	"fmt"

	"paragraphmerge/internal/content"
)

// ResolveConflict accepts one editor's text for a conflicted paragraph.
// The chosen editor's text wins, but citations from BOTH editors are
// retained and both editors stay listed as sources, so accepting one side
// can never overwrite the other side's citations.
func ResolveConflict(result *Result, paragraphID, acceptSide, resolvedBy string) (*MergedParagraph, error) {
	if acceptSide != content.EditorA && acceptSide != content.EditorB {
		return nil, fmt.Errorf("resolve: side must be %q or %q, got %q",
			content.EditorA, content.EditorB, acceptSide)
	}

	for index := range result.Paragraphs {
		paragraph := &result.Paragraphs[index]
		if paragraph.ID != paragraphID {
			continue
		}
		if paragraph.Conflict == nil {
			return nil, fmt.Errorf("resolve: paragraph %s has no conflict", paragraphID)
		}

		chosen := paragraph.Conflict.EditorAText
		if acceptSide == content.EditorB {
			chosen = paragraph.Conflict.EditorBText
		}

		paragraph.Text = chosen
		paragraph.Status = StatusMerged
		paragraph.Resolved = true
		paragraph.ResolvedBy = resolvedBy
		paragraph.Sources = []string{
			acceptSide,
			otherEditor(acceptSide),
			"base",
			"resolved-by:" + resolvedBy,
		}
		paragraph.Conflict = nil

		removeConflictID(result, paragraphID)
		return paragraph, nil
	}
	return nil, fmt.Errorf("resolve: paragraph %s not found", paragraphID)
}

func otherEditor(editor string) string {
	if editor == content.EditorA {
		return content.EditorB
	}
	return content.EditorA
}

func removeConflictID(result *Result, paragraphID string) {
	filtered := result.ConflictIDs[:0]
	for _, id := range result.ConflictIDs {
		if id != paragraphID {
			filtered = append(filtered, id)
		}
	}
	result.ConflictIDs = filtered
}
