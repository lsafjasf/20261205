package model

import "time"

// State is the persisted attachment lifecycle state.
type State string

const (
	StateUploading      State = "uploading"
	StateParsing        State = "parsing"
	StateIndexing       State = "indexing"
	StateReferencing    State = "referencing"
	StateReferenced     State = "referenced"
	StatePendingCleanup State = "pending_cleanup"
	StateDeleted        State = "deleted"
	StateCancelled      State = "cancelled"
)

// Attachment is the durable metadata record for one uploaded object.
type Attachment struct {
	ID            string    `json:"id"`
	OperationID   string    `json:"operation_id"`
	Filename      string    `json:"filename"`
	ContentType   string    `json:"content_type"`
	Size          int64     `json:"size"`
	State         State     `json:"state"`
	FailureReason string    `json:"failure_reason,omitempty"`
	Pages         int       `json:"pages,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Event is an append-only lifecycle transition. Sequence is global across
// attachments so a replay can be ordered exactly as it happened.
type Event struct {
	Sequence     int       `json:"sequence"`
	AttachmentID string    `json:"attachment_id"`
	Kind         string    `json:"kind"`
	From         State     `json:"from,omitempty"`
	To           State     `json:"to"`
	Detail       string    `json:"detail,omitempty"`
	At           time.Time `json:"at"`
}

// Reference is a live pointer from an answer or task to an attachment.
type Reference struct {
	ID           string    `json:"id"`
	AttachmentID string    `json:"attachment_id"`
	Kind         string    `json:"kind"`
	SourceID     string    `json:"source_id"`
	CreatedAt    time.Time `json:"created_at"`
}

// ReferenceCheck is the immutable evidence captured immediately before a
// cleanup attempt. Kept checks preserve the references that blocked deletion.
type ReferenceCheck struct {
	AttachmentID string      `json:"attachment_id"`
	CheckedAt    time.Time   `json:"checked_at"`
	Outcome      string      `json:"outcome"`
	References   []Reference `json:"references"`
}

// QuotaRecord is one idempotent entry in the per-operation quota ledger.
type QuotaRecord struct {
	ID           string    `json:"id"`
	OperationID  string    `json:"operation_id"`
	AttachmentID string    `json:"attachment_id"`
	Action       string    `json:"action"`
	Bytes        int64     `json:"bytes"`
	UsedAfter    int64     `json:"used_after"`
	Reason       string    `json:"reason"`
	At           time.Time `json:"at"`
}

// AttachmentsDoc is the on-disk attachment and event document.
type AttachmentsDoc struct {
	Attachments []Attachment `json:"attachments"`
	Events      []Event      `json:"events"`
}

// ReferencesDoc is the on-disk live-reference and check-history document.
type ReferencesDoc struct {
	References []Reference      `json:"references"`
	Checks     []ReferenceCheck `json:"checks"`
}

// QuotaDoc is the on-disk quota ledger document. UsedBytes is rebuilt from
// the records on startup so an interrupted write cannot duplicate usage.
type QuotaDoc struct {
	LimitBytes int64         `json:"limit_bytes"`
	UsedBytes  int64         `json:"used_bytes"`
	Records    []QuotaRecord `json:"records"`
}

// QuotaSummary is exposed by replay and list endpoints.
type QuotaSummary struct {
	LimitBytes     int64 `json:"limit_bytes"`
	UsedBytes      int64 `json:"used_bytes"`
	RemainingBytes int64 `json:"remaining_bytes"`
}

// ReplayBody is the stable, read-only snapshot used by lifecycle pages.
type ReplayBody struct {
	Attachment      Attachment       `json:"attachment"`
	Events          []Event          `json:"events"`
	References      []Reference      `json:"references"`
	ReferenceChecks []ReferenceCheck `json:"reference_checks"`
	QuotaRecords    []QuotaRecord    `json:"quota_records"`
	GeneratedAt     time.Time        `json:"generated_at"`
}

// ReplayDoc is the JSON returned by the replay endpoint.
type ReplayDoc struct {
	Replay ReplayBody   `json:"replay"`
	Quota  QuotaSummary `json:"quota"`
}
