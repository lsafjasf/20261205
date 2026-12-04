package lifecycle

import (
	"errors"
	"fmt"

	"attachmentlifecycle/internal/model"
)

var (
	ErrNotFound          = errors.New("attachment not found")
	ErrReferenceNotFound = errors.New("reference not found")
	ErrQuotaExceeded     = errors.New("attachment quota exceeded")
	ErrInvalidState      = errors.New("invalid lifecycle state")
	ErrInvalidInput      = errors.New("invalid attachment input")
)

// ParseFailure is returned after the failed state change has been persisted.
type ParseFailure struct {
	AttachmentID string
	Reason       string
}

func (e *ParseFailure) Error() string {
	return fmt.Sprintf("attachment parsing failed: %s", e.Reason)
}

// CleanupResult reports whether a cleanup recheck removed the attachment.
type CleanupResult struct {
	Attachment model.Attachment
	Check      model.ReferenceCheck
	Deleted    bool
}
