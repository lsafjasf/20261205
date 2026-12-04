package retention

import "errors"

type ErrorCode string

const (
	CodeInvalidArgument ErrorCode = "invalid_argument"
	CodeNotFound        ErrorCode = "not_found"
	CodeConflict        ErrorCode = "conflict"
	CodeAlreadyPurged   ErrorCode = "already_purged"
)

type DomainError struct {
	Code    ErrorCode
	Message string
}

func (e *DomainError) Error() string {
	return e.Message
}

func invalidError(message string) error {
	return &DomainError{Code: CodeInvalidArgument, Message: message}
}

func notFoundError(message string) error {
	return &DomainError{Code: CodeNotFound, Message: message}
}

func conflictError(message string) error {
	return &DomainError{Code: CodeConflict, Message: message}
}

func alreadyPurgedError(message string) error {
	return &DomainError{Code: CodeAlreadyPurged, Message: message}
}

func errorCode(err error) (ErrorCode, bool) {
	var domainErr *DomainError
	if errors.As(err, &domainErr) {
		return domainErr.Code, true
	}
	return "", false
}
