package lifecycle

import (
	"sort"
	"time"

	"attachmentlifecycle/internal/model"
)

// GetAttachment returns one durable attachment snapshot.
func (s *Service) GetAttachment(id string) (model.Attachment, error) {
	d, _, _ := s.store.Docs()
	att, ok := attachmentByID(&d, id)
	if !ok {
		return model.Attachment{}, ErrNotFound
	}
	return att, nil
}

// ListAttachments returns all attachments in creation order.
func (s *Service) ListAttachments() []model.Attachment {
	d, _, _ := s.store.Docs()
	out := make([]model.Attachment, len(d.Attachments))
	copy(out, d.Attachments)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out
}

// LiveReferences returns answer/task pointers that currently block deletion.
func (s *Service) LiveReferences(id string) []model.Reference {
	_, r, _ := s.store.Docs()
	return liveReferences(r.References, id)
}

// QuotaSummary returns the durable ledger totals.
func (s *Service) QuotaSummary() model.QuotaSummary {
	_, _, q := s.store.Docs()
	remaining := q.LimitBytes - q.UsedBytes
	if remaining < 0 {
		remaining = 0
	}
	return model.QuotaSummary{
		LimitBytes:     q.LimitBytes,
		UsedBytes:      q.UsedBytes,
		RemainingBytes: remaining,
	}
}

// Ledger returns deep copies of all three persisted documents.
func (s *Service) Ledger() (model.AttachmentsDoc, model.ReferencesDoc, model.QuotaDoc) {
	return s.store.Docs()
}

// Replay builds a read-only snapshot from the immutable event, reference-check,
// and quota documents. The lifecycle page renders exactly this snapshot.
func (s *Service) Replay(id string, generatedAt time.Time) (model.ReplayDoc, error) {
	d, r, q := s.store.Docs()
	att, ok := attachmentByID(&d, id)
	if !ok {
		return model.ReplayDoc{}, ErrNotFound
	}
	if generatedAt.IsZero() {
		generatedAt = s.now()
	}
	events := make([]model.Event, 0)
	for _, event := range d.Events {
		if event.AttachmentID == id {
			events = append(events, event)
		}
	}
	refs := liveReferences(r.References, id)
	checks := make([]model.ReferenceCheck, 0)
	for _, check := range r.Checks {
		if check.AttachmentID == id {
			copied := check
			copied.References = make([]model.Reference, len(check.References))
			copy(copied.References, check.References)
			checks = append(checks, copied)
		}
	}
	records := make([]model.QuotaRecord, 0)
	for _, rec := range q.Records {
		if rec.AttachmentID == id {
			records = append(records, rec)
		}
	}
	body := model.ReplayBody{
		Attachment:      att,
		Events:          events,
		References:      refs,
		ReferenceChecks: checks,
		QuotaRecords:    records,
		GeneratedAt:     atUTC(generatedAt),
	}
	return model.ReplayDoc{
		Replay: body,
		Quota:  s.QuotaSummary(),
	}, nil
}

// ObjectKeys reports which concrete objects remain for the replay page.
func (s *Service) ObjectKeys(id string) (temp, blob, index string, hasTemp, hasBlob, hasIndex bool) {
	temp = s.objects.TempObject(id)
	blob = s.objects.BlobObject(id)
	index = s.objects.IndexObject(id)
	return temp, blob, index, s.objects.Exists(temp), s.objects.Exists(blob), s.objects.Exists(index)
}
