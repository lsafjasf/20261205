package model

import "time"

// MediaKind groups attachments into the three parsing queues.
type MediaKind string

const (
	KindImage    MediaKind = "image"
	KindAudio    MediaKind = "audio"
	KindDocument MediaKind = "document"
	KindUnknown  MediaKind = "unknown"
)

// AttachmentStatus is the lifecycle state of a single attachment.
type AttachmentStatus string

const (
	StatusReceived        AttachmentStatus = "received"
	StatusQueued          AttachmentStatus = "queued"
	StatusScanning        AttachmentStatus = "scanning"
	StatusReady           AttachmentStatus = "ready"
	StatusFailedPermanent AttachmentStatus = "failed_permanent"
	StatusFailedRetryable AttachmentStatus = "failed_retryable"
	StatusParseSucceeded  AttachmentStatus = "parse_succeeded"
	StatusParseFailed     AttachmentStatus = "parse_failed"
)

// ErrorLocation records where inside the file a problem was detected.
type ErrorLocation struct {
	Offset  int64  `json:"offset"`
	Length  int    `json:"length,omitempty"`
	Marker  string `json:"marker,omitempty"`
	Section string `json:"section,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// Attachment is the persisted state of one uploaded file.
type Attachment struct {
	ID           string            `json:"id"`
	BatchID      string            `json:"batchId"`
	OriginalName string            `json:"originalName"`
	StoredPath   string            `json:"storedPath"`
	Size         int64             `json:"size"`
	DeclaredType string            `json:"declaredType"`
	DetectedType string            `json:"detectedType"`
	Format       string            `json:"format,omitempty"`
	Kind         MediaKind         `json:"kind"`
	Role         string            `json:"role"`
	Status       AttachmentStatus  `json:"status"`
	ErrorCode    string            `json:"errorCode,omitempty"`
	ErrorMsg     string            `json:"errorMsg,omitempty"`
	ErrorAt      *ErrorLocation    `json:"errorAt,omitempty"`
	Retryable    bool              `json:"retryable"`
	Attempts     int               `json:"attempts"`
	MaxAttempts  int               `json:"maxAttempts"`
	Queue        string            `json:"queue,omitempty"`
	Result       map[string]string `json:"result,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

// PermissionError describes an authorization denial for the upload page.
type PermissionError struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Role     string `json:"role"`
	Required string `json:"required,omitempty"`
}
