package lifecycle

import (
	"fmt"
	"strings"

	"attachmentlifecycle/internal/model"
	"attachmentlifecycle/internal/store"
)

func validReferenceKind(kind string) bool {
	return kind == "answer" || kind == "task"
}

// AddReference attaches a live answer or task pointer. Duplicate pointers are
// idempotent, and a pointer arriving during pending cleanup keeps the file.
func (s *Service) AddReference(id, kind, sourceID string) (model.Reference, model.Attachment, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	sourceID = strings.TrimSpace(sourceID)
	if !validReferenceKind(kind) {
		return model.Reference{}, model.Attachment{}, fmt.Errorf("%w: reference kind must be answer or task", ErrInvalidInput)
	}
	if sourceID == "" {
		return model.Reference{}, model.Attachment{}, fmt.Errorf("%w: source_id is required", ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := atUTC(s.now())
	var ref model.Reference
	var out model.Attachment
	err := s.store.Update(func(st *store.State) error {
		d := st.Attachments()
		att, ok := attachmentByID(d, id)
		if !ok {
			return ErrNotFound
		}
		switch att.State {
		case model.StateReferencing, model.StateReferenced, model.StatePendingCleanup:
		default:
			return fmt.Errorf("%w: cannot add reference from %s", ErrInvalidState, att.State)
		}
		r := st.References()
		if existing, ok := referenceBySource(r.References, id, kind, sourceID); ok {
			ref = existing
			out = att
			return nil
		}
		count := len(liveReferences(r.References, id))
		refID := s.ids("ref_", "reference|"+id+"|"+kind+"|"+sourceID)
		ref = model.Reference{
			ID:           refID,
			AttachmentID: id,
			Kind:         kind,
			SourceID:     sourceID,
			CreatedAt:    now,
		}
		r.References = append(r.References, ref)
		from := att.State
		att.State = model.StateReferenced
		att.UpdatedAt = now
		replaceAttachment(d, att)
		detail := fmt.Sprintf("%s %s now references %s", kind, sourceID, att.Filename)
		if count == 0 {
			detail = "first live reference keeps the attachment available"
		}
		appendEvent(d, model.Event{
			AttachmentID: id,
			Kind:         "reference_added",
			From:         from,
			To:           model.StateReferenced,
			Detail:       detail,
			At:           now,
		})
		out = att
		return nil
	})
	return ref, out, err
}

// RemoveReference deletes one live pointer and derives the next state from the
// remaining references, never from a cached state flag.
func (s *Service) RemoveReference(id, refID string) (model.Attachment, error) {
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
		r := st.References()
		index := -1
		var ref model.Reference
		for i, candidate := range r.References {
			if candidate.ID == refID && candidate.AttachmentID == id {
				index, ref = i, candidate
				break
			}
		}
		if index < 0 {
			return ErrReferenceNotFound
		}
		r.References = append(r.References[:index], r.References[index+1:]...)
		remaining := liveReferences(r.References, id)
		from := att.State
		switch {
		case att.State == model.StatePendingCleanup:
			if len(remaining) == 0 {
				att.State = model.StatePendingCleanup
			} else {
				att.State = model.StateReferenced
			}
		case len(remaining) == 0:
			att.State = model.StateReferencing
		default:
			att.State = model.StateReferenced
		}
		att.UpdatedAt = now
		replaceAttachment(d, att)
		detail := fmt.Sprintf("%s %s no longer references the attachment", ref.Kind, ref.SourceID)
		if len(remaining) == 0 {
			detail = ref.Kind + " " + ref.SourceID + " no longer references the attachment; no live references remain"
		}
		appendEvent(d, model.Event{
			AttachmentID: id,
			Kind:         "reference_removed",
			From:         from,
			To:           att.State,
			Detail:       detail,
			At:           now,
		})
		out = att
		return nil
	})
	return out, err
}

func referenceBySource(refs []model.Reference, attachmentID, kind, sourceID string) (model.Reference, bool) {
	for _, ref := range refs {
		if ref.AttachmentID == attachmentID && ref.Kind == kind && ref.SourceID == sourceID {
			return ref, true
		}
	}
	return model.Reference{}, false
}

func liveReferences(refs []model.Reference, attachmentID string) []model.Reference {
	out := make([]model.Reference, 0)
	for _, ref := range refs {
		if ref.AttachmentID == attachmentID {
			out = append(out, ref)
		}
	}
	return out
}
