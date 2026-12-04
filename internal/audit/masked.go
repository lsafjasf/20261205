package audit

import "time"

// MaskedValue replaces one sensitive scalar in an exported payload.
// Display is the human-safe mask; Hash is the deterministic correlation
// id that survives masking and links the same value across events.
type MaskedValue struct {
	Masked   bool   `json:"masked"`
	Field    string `json:"field"`
	Strategy string `json:"strategy"`
	Display  string `json:"display"`
	Hash     string `json:"hash"`
}

// FieldOccurrence records one masked leaf inside a MaskedEvent.
type FieldOccurrence struct {
	Field    string `json:"field"`
	Strategy string `json:"strategy"`
	Display  string `json:"display"`
	Hash     string `json:"hash"`
}

// MaskedActor is the export-safe projection of Actor. The Email/Phone
// slots hold MaskedValue when present.
type MaskedActor struct {
	UserID string `json:"user_id"`
	Role   string `json:"role,omitempty"`
	Email  any    `json:"email,omitempty"`
	Phone  any    `json:"phone,omitempty"`
}

// MaskedEvent is the export-safe projection of Event. It is a concrete
// type (not a map) so that persisted bundles round-trip with typed
// fields for the HTML audit page and JSON consumers.
type MaskedEvent struct {
	Seq          int64             `json:"seq"`
	EventID      string            `json:"event_id"`
	TraceID      string            `json:"trace_id"`
	Kind         Kind              `json:"kind"`
	Timestamp    time.Time         `json:"ts"`
	Actor        MaskedActor       `json:"actor"`
	Status       string            `json:"status"`
	DurationMS   int64             `json:"duration_ms,omitempty"`
	Payload      map[string]any    `json:"payload,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	MaskedFields []FieldOccurrence `json:"masked_fields,omitempty"`
}
