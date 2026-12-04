// Package content defines the AI-generated document model shared by the
// editors: paragraphs, citations and editable drafts.
package content

// Citation is an attachment that belongs to a paragraph. Citations are
// identified by CitationID so that accepting one editor's text change can
// never silently discard the other editor's citation.
type Citation struct {
	CitationID string `json:"citation_id"`
	SourceID   string `json:"source_id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	AddedBy    string `json:"added_by"`
}

// Paragraph is a single merge unit. All concurrent merging and rollback
// operations work at this granularity.
type Paragraph struct {
	ID        string     `json:"id"`
	Text      string     `json:"text"`
	Citations []Citation `json:"citations,omitempty"`
}

// Draft is one editor's local copy of an AI-generated document.
type Draft struct {
	EditorID   string      `json:"editor_id"`
	DocumentID string      `json:"document_id"`
	BaseID     string      `json:"base_id"`
	Paragraphs []Paragraph `json:"paragraphs"`
}

// Map returns paragraphs keyed by ID for constant-time lookup.
func (d Draft) Map() map[string]Paragraph {
	out := make(map[string]Paragraph, len(d.Paragraphs))
	for _, p := range d.Paragraphs {
		out[p.ID] = p
	}
	return out
}

// OrderedIDs returns paragraph IDs in document order.
func (d Draft) OrderedIDs() []string {
	ids := make([]string, 0, len(d.Paragraphs))
	for _, p := range d.Paragraphs {
		ids = append(ids, p.ID)
	}
	return ids
}
