package store

import "time"

// Source is a stable, versioned citation source. Its ID never changes across
// versions, so copied text can carry a stable source identifier.
type Source struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	URI       string    `json:"uri"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Locator points at a precise position inside an attachment.
type Locator struct {
	AttachmentID string `json:"attachment_id"`
	Page         int    `json:"page,omitempty"`
	Line         int    `json:"line,omitempty"`
	CharStart    int    `json:"char_start,omitempty"`
	CharEnd      int    `json:"char_end,omitempty"`
}

// Evidence is an immutable, content-addressed snapshot of a source excerpt at
// one source version. A citation always pins one concrete evidence record.
type Evidence struct {
	ID            string    `json:"id"`
	SourceID      string    `json:"source_id"`
	SourceVersion int       `json:"source_version"`
	Locator       Locator   `json:"locator"`
	Quote         string    `json:"quote"`
	Hash          string    `json:"hash"`
	CreatedAt     time.Time `json:"created_at"`
	// SupersededBy holds the evidence id created from the same locator after a
	// source update. The old record stays immutable and readable.
	SupersededBy string `json:"superseded_by,omitempty"`
}

// Citation is the inline marker embedded in a generated sentence. EvidenceID
// is pinned, so hover / expand / jump all resolve the same evidence version.
type Citation struct {
	ID         string `json:"id"`
	EvidenceID string `json:"evidence_id"`
	// Stale is set when the underlying source produced a newer version. It is
	// persisted to JSON and cleared when the sentence is regenerated.
	Stale bool `json:"stale"`
}

// Sentence is a generated unit of content carrying inline citations.
type Sentence struct {
	ID        string     `json:"id"`
	Text      string     `json:"text"`
	Citations []Citation `json:"citations"`
}

// Document groups generated sentences.
type Document struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Sentences []Sentence `json:"sentences"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Attachment is a retrievable file belonging to a source.
type Attachment struct {
	ID        string `json:"id"`
	SourceID  string `json:"source_id"`
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	// File is the on-disk path relative to the store data directory.
	File string `json:"file"`
}

// Event records a state transition for audit/debug purposes.
type Event struct {
	At      time.Time      `json:"at"`
	Kind    string         `json:"kind"`
	Payload map[string]any `json:"payload"`
}
