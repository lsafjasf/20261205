package lifecycle

import (
	"fmt"

	"attachmentlifecycle/internal/model"
	"attachmentlifecycle/internal/store"
)

// QueueCleanup moves an eligible attachment into pending_cleanup. The actual
// delete only happens after ProcessCleanup captures a fresh reference check.
func (s *Service) QueueCleanup(id string) (model.Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := atUTC(s.now())
	var out model.Attachment
	err := s.store.Update(func(st *store.State) error {
		d := st.Attachments()
		att, ok := attachmentByID(d, id)
		if !ok {
			return ErrNotFound
		}
		switch att.State {
		case model.StateDeleted, model.StateCancelled, model.StatePendingCleanup:
			out = att
			return nil
		case model.StateReferencing, model.StateReferenced:
			from := att.State
			att.State = model.StatePendingCleanup
			att.UpdatedAt = now
			replaceAttachment(d, att)
			appendEvent(d, model.Event{
				AttachmentID: id,
				Kind:         "cleanup_requested",
				From:         from,
				To:           model.StatePendingCleanup,
				Detail:       "cleanup queued; references will be rechecked before deletion",
				At:           now,
			})
			out = att
			return nil
		default:
			return fmt.Errorf("%w: cannot queue cleanup from %s", ErrInvalidState, att.State)
		}
	})
	return out, err
}

// ProcessCleanup rechecks every live pointer while the store mutation lock is
// held and only deletes when the snapshot is empty.
func (s *Service) ProcessCleanup(id string) (CleanupResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := atUTC(s.now())
	var result CleanupResult
	err := s.store.Update(func(st *store.State) error {
		d := st.Attachments()
		att, ok := attachmentByID(d, id)
		if !ok {
			return ErrNotFound
		}
		if att.State == model.StateDeleted {
			result.Attachment = att
			result.Deleted = true
			return nil
		}
		if att.State != model.StatePendingCleanup {
			return fmt.Errorf("%w: cannot process cleanup from %s", ErrInvalidState, att.State)
		}
		refs := liveReferences(st.References().References, id)
		check := model.ReferenceCheck{
			AttachmentID: id,
			CheckedAt:    now,
			References:   make([]model.Reference, len(refs)),
		}
		copy(check.References, refs)
		if len(refs) > 0 {
			check.Outcome = "kept"
			st.References().Checks = append(st.References().Checks, check)
			att.State = model.StateReferenced
			att.UpdatedAt = now
			replaceAttachment(d, att)
			appendEvent(d, model.Event{
				AttachmentID: id,
				Kind:         "cleanup_kept",
				From:         model.StatePendingCleanup,
				To:           model.StateReferenced,
				Detail:       fmt.Sprintf("reference recheck found %d live reference(s); deletion refused", len(refs)),
				At:           now,
			})
			result.Deleted = false
		} else {
			check.Outcome = "deleted"
			st.References().Checks = append(st.References().Checks, check)
			att.State = model.StateDeleted
			att.UpdatedAt = now
			replaceAttachment(d, att)
			releaseQuota(st, model.QuotaRecord{
				ID:           quotaRecordID("release", att.OperationID),
				OperationID:  att.OperationID,
				AttachmentID: id,
				Action:       "release",
				Bytes:        att.Size,
				Reason:       "attachment deleted after reference recheck",
				At:           now,
			})
			appendEvent(d, model.Event{
				AttachmentID: id,
				Kind:         "cleanup_deleted",
				From:         model.StatePendingCleanup,
				To:           model.StateDeleted,
				Detail:       "reference recheck found no live references; objects and quota released",
				At:           now,
			})
			result.Deleted = true
		}
		result.Attachment = att
		result.Check = check
		return nil
	})
	if err != nil {
		return CleanupResult{}, err
	}
	if result.Deleted && result.Attachment.State == model.StateDeleted {
		if err := s.objects.RemoveAll(id); err != nil {
			return result, err
		}
	}
	return result, nil
}

// Cleanup queues and immediately processes one cleanup attempt.
func (s *Service) Cleanup(id string) (CleanupResult, error) {
	if _, err := s.QueueCleanup(id); err != nil {
		return CleanupResult{}, err
	}
	return s.ProcessCleanup(id)
}

// CancelUpload removes temporary objects and refunds the reservation once.
func (s *Service) CancelUpload(id string) (model.Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := atUTC(s.now())
	var out model.Attachment
	err := s.store.Update(func(st *store.State) error {
		d := st.Attachments()
		att, ok := attachmentByID(d, id)
		if !ok {
			return ErrNotFound
		}
		switch att.State {
		case model.StateCancelled:
			out = att
			return nil
		case model.StateUploading:
			att.State = model.StateCancelled
			att.UpdatedAt = now
			replaceAttachment(d, att)
			releaseQuota(st, model.QuotaRecord{
				ID:           quotaRecordID("release", att.OperationID),
				OperationID:  att.OperationID,
				AttachmentID: id,
				Action:       "release",
				Bytes:        att.Size,
				Reason:       "user cancelled upload",
				At:           now,
			})
			appendEvent(d, model.Event{
				AttachmentID: id,
				Kind:         "upload_cancelled",
				From:         model.StateUploading,
				To:           model.StateCancelled,
				Detail:       "temporary object removed and quota released",
				At:           now,
			})
			out = att
			return nil
		default:
			return fmt.Errorf("%w: upload can only be cancelled while uploading", ErrInvalidState)
		}
	})
	if err != nil {
		return model.Attachment{}, err
	}
	if err := s.objects.RemoveAll(id); err != nil {
		return out, err
	}
	return out, nil
}

// DeleteAttachment cancels an in-flight upload and otherwise routes through
// the reference-checked cleanup path.
func (s *Service) DeleteAttachment(id string) (CleanupResult, error) {
	att, err := s.GetAttachment(id)
	if err != nil {
		return CleanupResult{}, err
	}
	if att.State == model.StateUploading {
		cancelled, err := s.CancelUpload(id)
		if err != nil {
			return CleanupResult{}, err
		}
		return CleanupResult{Attachment: cancelled, Deleted: true}, nil
	}
	if att.State == model.StateCancelled || att.State == model.StateDeleted {
		return CleanupResult{Attachment: att, Deleted: true}, nil
	}
	return s.Cleanup(id)
}
