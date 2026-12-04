package queue

import (
	"errors"
	"fmt"

	"multimodal-upload/internal/model"
)

// Retry re-enqueues exactly one failed attachment without touching any
// other file in its batch. Corrupted files are accepted as well so the
// scan can deterministically re-report the stored error location.
func (m *Manager) Retry(id string) (*model.Attachment, error) {
	att, ok := m.state.Get(id)
	if !ok {
		return nil, ErrNotFound
	}

	switch att.Status {
	case model.StatusQueued, model.StatusScanning:
		return nil, ErrBusy
	case model.StatusParseSucceeded:
		return nil, ErrAlreadyDone
	}

	if att.Attempts >= att.MaxAttempts && att.Status == model.StatusParseFailed {
		return nil, fmt.Errorf("%w: 已达到最大尝试次数 %d", ErrMaxAttempts, att.MaxAttempts)
	}

	updated, err := m.state.Update(id, func(a *model.Attachment) {
		a.Status = model.StatusReceived
		a.ErrorCode = ""
		a.ErrorMsg = ""
		a.ErrorAt = nil
	})
	if err != nil {
		return nil, err
	}
	if err := m.Enqueue(updated); err != nil {
		return nil, err
	}
	return updated, nil
}

// Sentinel errors for retry decisions.
var (
	ErrNotFound    = errors.New("附件不存在")
	ErrBusy        = errors.New("附件正在处理中，不能重试")
	ErrAlreadyDone = errors.New("附件已解析成功，无需重试")
	ErrMaxAttempts = errors.New("超过最大尝试次数")
)
