package engine

import (
	"time"

	"multimodalchat/internal/attachment"
)

// Message status values.
const (
	StatusComplete  = "complete"
	StatusPartial   = "partial-failed"
	StatusRecovered = "recovered"
)

// PartKind enumerates the fragment kinds that share one ordered stream.
const (
	PartText       = "text"
	PartAttachment = "attachment"
	PartToolResult = "tool-result"
)

// Part is one retryable fragment of a message.
type Part struct {
	Kind       string
	Text       string
	Attachment *attachment.Attachment
	ToolCall   string
	ToolOutput string
	OK         bool
	ArrivedAt  time.Time
}

// Message aggregates text and attachment fragments submitted together.
type Message struct {
	ID        string
	Role      string
	Parts     []*Part
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Status rolls fragment states up to a message-level state.
func (m *Message) Status() string {
	failed, recovered := false, false
	for _, part := range m.Parts {
		if part.Kind != PartAttachment || part.Attachment == nil {
			continue
		}
		switch part.Attachment.Status {
		case attachment.StatusFailed:
			failed = true
		case attachment.StatusRecovered:
			recovered = true
		}
	}
	switch {
	case failed:
		return StatusPartial
	case recovered:
		return StatusRecovered
	default:
		return StatusComplete
	}
}

// FailedParts returns only the attachment fragments still in a failed state.
func (m *Message) FailedParts() []*Part {
	out := make([]*Part, 0)
	for _, part := range m.Parts {
		if part.Kind == PartAttachment && part.Attachment != nil &&
			part.Attachment.Status == attachment.StatusFailed {
			out = append(out, part)
		}
	}
	return out
}

// TextPayload is the stream payload for a text fragment.
type TextPayload struct {
	MessageID string `json:"messageId"`
	Text      string `json:"text"`
}

// ToolPayload is the stream payload for a tool-result fragment.
type ToolPayload struct {
	MessageID string `json:"messageId"`
	Call      string `json:"call"`
	Output    string `json:"output"`
}

// AttachmentPayload is the stream payload for attachment state changes.
type AttachmentPayload struct {
	MessageID  string          `json:"messageId"`
	Attachment attachment.View `json:"attachment"`
}

// FailedRecord is archived whenever an attachment parse attempt fails.
type FailedRecord struct {
	MessageID    string `json:"messageId"`
	AttachmentID string `json:"attachmentId"`
	Name         string `json:"name"`
	Hash         string `json:"hash"`
	Attempt      int    `json:"attempt"`
	Error        string `json:"error"`
	Recoverable  bool   `json:"recoverable"`
	At           string `json:"at"`
}
