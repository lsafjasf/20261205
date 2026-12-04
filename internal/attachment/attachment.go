// Package attachment models multimodal attachments, their mock parsing and
// content-based deduplication.
package attachment

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// Status values cover the recoverable lifecycle of an attachment.
const (
	StatusPending   = "pending"
	StatusParsed    = "parsed"
	StatusDedupped  = "dedupped"
	StatusRetrying  = "retrying"
	StatusRecovered = "recovered"
	StatusFailed    = "failed"
)

// Attachment is a single attachment fragment inside a chat message.
type Attachment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Content   []byte `json:"content,omitempty"`
	Hash      string `json:"hash"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	Error     string `json:"error,omitempty"`
	parse     *ParseView
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ParseView is the parse result returned by the local mock parser.
type ParseView struct {
	Summary  string `json:"summary"`
	MIME     string `json:"mime"`
	Bytes    int    `json:"bytes"`
	Duration string `json:"duration"`
}

// Fingerprint returns the content hash used for dedup and retry merging.
func Fingerprint(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// New builds an attachment with a precomputed fingerprint.
func New(id, name, kind string, content []byte, now time.Time) *Attachment {
	return &Attachment{
		ID:        id,
		Name:      name,
		Kind:      kind,
		Content:   append([]byte(nil), content...),
		Hash:      Fingerprint(content),
		Status:    StatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// View is the JSON-safe rendering of an attachment without raw content.
type View struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Kind      string     `json:"kind"`
	Hash      string     `json:"hash"`
	Status    string     `json:"status"`
	Attempts  int        `json:"attempts"`
	Error     string     `json:"error,omitempty"`
	Parse     *ParseView `json:"parse,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// AsView renders an attachment for the conversation page and JSON output.
func (a *Attachment) AsView() View {
	return View{
		ID:        a.ID,
		Name:      a.Name,
		Kind:      a.Kind,
		Hash:      a.Hash,
		Status:    a.Status,
		Attempts:  a.Attempts,
		Error:     a.Error,
		Parse:     a.parse,
		CreatedAt: a.CreatedAt,
		UpdatedAt: a.UpdatedAt,
	}
}

// SetParse records a successful local parse result on the attachment.
func (a *Attachment) SetParse(view *ParseView) {
	a.parse = view
}
