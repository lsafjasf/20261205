// Package merge performs concurrent paragraph-level three-way merging of
// two locally edited AI-content drafts and marks semantic conflicts.
// Everything in this package uses only the Go 1.24 standard library.
package merge

import (
	"paragraphmerge/internal/content"
	"paragraphmerge/internal/source"
)

// Paragraph status values carried by a merged paragraph.
const (
	StatusUnchanged        = "unchanged"
	StatusMerged           = "merged"
	StatusSemanticConflict = "semantic_conflict"
	StatusAdded            = "added"
	StatusDeleteConflict   = "delete_conflict"
)

// Conflict describes why two editors' changes to the same paragraph cannot
// be auto-merged.
type Conflict struct {
	ParagraphID   string  `json:"paragraph_id"`
	Kind          string  `json:"kind"`
	SemanticScore float64 `json:"semantic_score"`
	Message       string  `json:"message"`
	BaseText      string  `json:"base_text"`
	EditorAText   string  `json:"editor_a_text"`
	EditorBText   string  `json:"editor_b_text"`
}

// MergedParagraph is the merge output for one paragraph ID. Both editors'
// provenance is preserved even when one side wins the text.
type MergedParagraph struct {
	ID         string             `json:"id"`
	Text       string             `json:"text"`
	Status     string             `json:"status"`
	Sources    []string           `json:"sources"`
	Citations  []content.Citation `json:"citations,omitempty"`
	Conflict   *Conflict          `json:"conflict,omitempty"`
	Resolved   bool               `json:"resolved"`
	ResolvedBy string             `json:"resolved_by,omitempty"`
}

// Result is the full merge output for a document.
type Result struct {
	DocumentID  string                 `json:"document_id"`
	BaseID      string                 `json:"base_id"`
	EditorAID   string                 `json:"editor_a_id"`
	EditorBID   string                 `json:"editor_b_id"`
	Paragraphs  []MergedParagraph      `json:"paragraphs"`
	ConflictIDs []string               `json:"conflict_ids"`
	SourcePages map[string]source.Page `json:"-"`
}
