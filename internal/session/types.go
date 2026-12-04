// Package session defines the cross-device session domain model and the
// three-way merge used when several devices edit the same session.
package session

import "time"

// Session is the unit restored across devices. Only fields listed in the
// requirement (messages, attachment references, model version and unfinished
// tool steps) are synced through the Go 1.24 standard-library backend.
type Session struct {
	ID           string          `json:"id"`
	Revision     int64           `json:"revision"`
	Messages     []Message       `json:"messages"`
	Attachments  []AttachmentRef `json:"attachments"`
	ModelVersion string          `json:"modelVersion"`
	ToolSteps    []ToolStep      `json:"toolSteps"`
	UpdatedAt    time.Time       `json:"updatedAt"`
}

// Message is split into paragraphs so concurrent edits can be merged at
// paragraph granularity instead of overwriting the whole message.
type Message struct {
	ID         string      `json:"id"`
	Role       string      `json:"role"`
	Paragraphs []Paragraph `json:"paragraphs"`
	Deleted    bool        `json:"deleted,omitempty"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// Paragraph is the smallest conflictable unit of a message.
type Paragraph struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	Deleted   bool      `json:"deleted,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AttachmentRef is a reference to an attachment blob. The blob itself is not
// transferred; devices resolve it through the storage URI.
type AttachmentRef struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	StorageURI string    `json:"storageUri"`
	SHA256     string    `json:"sha256,omitempty"`
	DeviceID   string    `json:"deviceId"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// SideEffect is an observable consequence of running a tool step. Side
// effects are merged as append-only sets keyed by their idempotency key.
type SideEffect struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Fingerprint string `json:"fingerprint"`
	Detail      string `json:"detail,omitempty"`
}

// ToolStep is an unfinished (or finished) tool invocation that must be
// restored on the new device without replaying side effects twice.
type ToolStep struct {
	ID        string       `json:"id"`
	Tool      string       `json:"tool"`
	Input     string       `json:"input,omitempty"`
	Status    string       `json:"status"`
	Effects   []SideEffect `json:"effects,omitempty"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

// ConflictKind enumerates the dimensions on which edits can conflict.
type ConflictKind string

const (
	ConflictParagraph    ConflictKind = "paragraph"
	ConflictToolStatus   ConflictKind = "tool_status"
	ConflictToolEffect   ConflictKind = "tool_effect"
	ConflictAttachment   ConflictKind = "attachment"
	ConflictModelVersion ConflictKind = "model_version"
)

// Resolution states how a conflict on the readable conflict page was settled.
type Resolution string

const (
	ResolutionUnresolved Resolution = "unresolved"
	ResolutionLocal      Resolution = "local"
	ResolutionRemote     Resolution = "remote"
	ResolutionMerged     Resolution = "merged"
)

// Conflict records one diverging edit. It is never silently overwritten: a
// human must read the conflict page and pick a resolution.
type Conflict struct {
	ID          string       `json:"id"`
	SessionID   string       `json:"sessionId"`
	Kind        ConflictKind `json:"kind"`
	EntityPath  string       `json:"entityPath"`
	BaseValue   string       `json:"baseValue,omitempty"`
	LocalValue  string       `json:"localValue,omitempty"`
	RemoteValue string       `json:"remoteValue,omitempty"`
	Resolution  Resolution   `json:"resolution"`
	DeviceID    string       `json:"deviceId"`
	CreatedAt   time.Time    `json:"createdAt"`
	ResolvedAt  *time.Time   `json:"resolvedAt,omitempty"`
}
