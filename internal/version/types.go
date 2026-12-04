// Package version persists merged document versions and paragraph-level
// rollbacks to JSON files on the local filesystem.
package version

import (
	"time"

	"paragraphmerge/internal/merge"
)

// Version is an immutable snapshot of a merged document. Every merge or
// rollback writes a new Version rather than mutating an existing one.
type Version struct {
	VersionID   string                    `json:"version_id"`
	DocumentID  string                    `json:"document_id"`
	BaseID      string                    `json:"base_id"`
	ParentID    string                    `json:"parent_id,omitempty"`
	Owner       string                    `json:"owner"`
	CreatedAt   time.Time                 `json:"created_at"`
	Note        string                    `json:"note,omitempty"`
	Paragraphs  []merge.MergedParagraph   `json:"paragraphs"`
	ConflictIDs []string                  `json:"conflict_ids"`
	SourcePages map[string]SourceSnapshot `json:"source_pages"`
}

// SourceSnapshot is the stored view of a source page read through the
// source.Provider interface at merge time.
type SourceSnapshot struct {
	SourceID  string `json:"source_id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Domain    string `json:"domain"`
	Excerpt   string `json:"excerpt"`
	Retrieved string `json:"retrieved"`
}

// Rollback describes one paragraph-level rollback action.
type Rollback struct {
	RollbackID    string    `json:"rollback_id"`
	NewVersionID  string    `json:"new_version_id"`
	FromVersionID string    `json:"from_version_id"`
	DocumentID    string    `json:"document_id"`
	ParagraphID   string    `json:"paragraph_id"`
	Owner         string    `json:"owner"`
	Reason        string    `json:"reason,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}
