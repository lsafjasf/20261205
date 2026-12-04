package lifecycle

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"attachmentlifecycle/internal/mocksample"
	"attachmentlifecycle/internal/model"
	"attachmentlifecycle/internal/store"
)

// Parser is the local deterministic parse boundary.
type Parser interface {
	Parse(filename, contentType string) (mocksample.Result, error)
}

// Options configures the lifecycle service.
type Options struct {
	ObjectDir string
	Now       func() time.Time
	IDs       func(prefix, seed string) string
}

// Service serializes lifecycle mutations and persists every transition.
type Service struct {
	mu      sync.Mutex
	store   *store.Store
	parser  Parser
	objects *ObjectStore
	now     func() time.Time
	ids     func(prefix, seed string) string
}

// New opens the lifecycle service and repairs its quota ledger from persisted
// records, so a restart after a partial failure cannot double-charge.
func New(st *store.Store, parser Parser, opts Options) (*Service, error) {
	if st == nil {
		return nil, fmt.Errorf("store is required")
	}
	if parser == nil {
		return nil, fmt.Errorf("parser is required")
	}
	if opts.ObjectDir == "" {
		opts.ObjectDir = filepath.Join("data", "objects")
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}
	if opts.IDs == nil {
		opts.IDs = randomID
	}
	s := &Service{
		store:   st,
		parser:  parser,
		objects: NewObjectStore(opts.ObjectDir),
		now:     opts.Now,
		ids:     opts.IDs,
	}
	if err := s.recoverLedger(); err != nil {
		return nil, err
	}
	return s, nil
}

func randomID(prefix, _ string) string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", prefix, time.Now().UnixNano())))
		return prefix + hex.EncodeToString(sum[:])[:24]
	}
	return prefix + hex.EncodeToString(buf)
}

func stableID(prefix, seed string, width int) string {
	sum := sha256.Sum256([]byte(seed))
	value := hex.EncodeToString(sum[:])
	if width > len(value) {
		width = len(value)
	}
	return prefix + value[:width]
}

// CreateInput describes a new upload. Content is optional: when omitted, the
// object store allocates a placeholder matching Size.
type CreateInput struct {
	OperationID string
	Filename    string
	ContentType string
	Size        int64
	Content     []byte
}

// CreateUpload reserves quota and creates the temporary object. A repeated
// operation ID returns the existing attachment without reserving again.
func (s *Service) CreateUpload(in CreateInput) (model.Attachment, bool, error) {
	if err := validateCreate(&in, s.now()); err != nil {
		return model.Attachment{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := atUTC(s.now())
	var created model.Attachment
	var createdNew bool
	err := s.store.Update(func(st *store.State) error {
		d := st.Attachments()
		if existing, ok := attachmentByOperation(d, in.OperationID); ok {
			created = existing
			createdNew = false
			return nil
		}
		id := s.ids("att_", "attachment|"+in.OperationID)
		att := model.Attachment{
			ID:          id,
			OperationID: in.OperationID,
			Filename:    in.Filename,
			ContentType: in.ContentType,
			Size:        in.Size,
			State:       model.StateUploading,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.objects.CreateTemp(id, att.Size, in.Content); err != nil {
			return err
		}
		reserve := model.QuotaRecord{
			ID:           quotaRecordID("reserve", in.OperationID),
			OperationID:  in.OperationID,
			AttachmentID: id,
			Action:       "reserve",
			Bytes:        att.Size,
			Reason:       "upload accepted",
			At:           now,
		}
		if err := reserveQuota(st, reserve); err != nil {
			_ = s.objects.RemoveAll(id)
			return err
		}
		d.Attachments = append(d.Attachments, att)
		appendEvent(d, model.Event{
			AttachmentID: att.ID,
			Kind:         "upload_started",
			To:           model.StateUploading,
			Detail:       "quota reserved for " + att.Filename,
			At:           now,
		})
		created = att
		createdNew = true
		return nil
	})
	if err != nil {
		if createdNew {
			_ = s.objects.RemoveAll(created.ID)
		}
		return model.Attachment{}, false, err
	}
	return created, createdNew, nil
}

func validateCreate(in *CreateInput, now time.Time) error {
	in.Filename = strings.TrimSpace(in.Filename)
	in.OperationID = strings.TrimSpace(in.OperationID)
	in.ContentType = strings.TrimSpace(in.ContentType)
	if in.Filename == "" {
		return fmt.Errorf("%w: filename is required", ErrInvalidInput)
	}
	if in.OperationID == "" {
		seed := fmt.Sprintf("%s|%d", in.Filename, now.UnixNano())
		in.OperationID = stableID("upload_", seed, 16)
	}
	if in.ContentType == "" {
		in.ContentType = "application/octet-stream"
	}
	if in.Size < 0 {
		return fmt.Errorf("%w: size cannot be negative", ErrInvalidInput)
	}
	if len(in.Content) > 0 {
		if in.Size == 0 {
			in.Size = int64(len(in.Content))
		} else if in.Size != int64(len(in.Content)) {
			return fmt.Errorf("%w: size does not match content", ErrInvalidInput)
		}
	}
	return nil
}

// CompleteUpload promotes the temporary object and starts parsing.
func (s *Service) CompleteUpload(id string) (model.Attachment, error) {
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
		case model.StateUploading:
			att.State = model.StateParsing
			att.UpdatedAt = now
			replaceAttachment(d, att)
			appendEvent(d, model.Event{
				AttachmentID: id,
				Kind:         "upload_completed",
				From:         model.StateUploading,
				To:           model.StateParsing,
				Detail:       "temporary object promoted to blob",
				At:           now,
			})
			commitQuota(st, model.QuotaRecord{
				ID:           quotaRecordID("commit", att.OperationID),
				OperationID:  att.OperationID,
				AttachmentID: id,
				Action:       "commit",
				Bytes:        att.Size,
				Reason:       "upload finalized",
				At:           now,
			})
		case model.StateParsing, model.StateIndexing, model.StateReferencing,
			model.StateReferenced, model.StatePendingCleanup:
			// Retrying completion is safe; the quota commit is idempotent.
			commitQuota(st, model.QuotaRecord{
				ID:           quotaRecordID("commit", att.OperationID),
				OperationID:  att.OperationID,
				AttachmentID: id,
				Action:       "commit",
				Bytes:        att.Size,
				Reason:       "upload finalized",
				At:           now,
			})
		default:
			return fmt.Errorf("%w: cannot complete upload from %s", ErrInvalidState, att.State)
		}
		out = att
		return nil
	})
	if err != nil {
		return model.Attachment{}, err
	}
	if out.State == model.StateParsing {
		if err := s.objects.Promote(id); err != nil {
			return model.Attachment{}, err
		}
	}
	return out, nil
}

// ParseAttachment runs the local mock parser. A fixture failure is persisted
// as pending_cleanup and returned as *ParseFailure.
func (s *Service) ParseAttachment(id string) (model.Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := atUTC(s.now())
	var out model.Attachment
	var parseErr error
	err := s.store.Update(func(st *store.State) error {
		d := st.Attachments()
		att, ok := attachmentByID(d, id)
		if !ok {
			return ErrNotFound
		}
		switch att.State {
		case model.StateParsing:
		case model.StateIndexing, model.StateReferencing, model.StateReferenced:
			out = att
			return nil
		case model.StatePendingCleanup:
			if att.FailureReason != "" {
				out = att
				parseErr = &ParseFailure{AttachmentID: id, Reason: att.FailureReason}
				return nil
			}
			return fmt.Errorf("%w: cannot parse from %s", ErrInvalidState, att.State)
		default:
			return fmt.Errorf("%w: cannot parse from %s", ErrInvalidState, att.State)
		}
		result, err := s.parser.Parse(att.Filename, att.ContentType)
		if err != nil {
			reason := err.Error()
			att.State = model.StatePendingCleanup
			att.FailureReason = reason
			att.UpdatedAt = now
			replaceAttachment(d, att)
			appendEvent(d, model.Event{
				AttachmentID: id,
				Kind:         "parse_failed",
				From:         model.StateParsing,
				To:           model.StatePendingCleanup,
				Detail:       "attachment parsing failed: " + reason,
				At:           now,
			})
			out = att
			parseErr = &ParseFailure{AttachmentID: id, Reason: reason}
			return nil
		}
		if err := s.objects.WriteIndex(att, result.Pages); err != nil {
			return err
		}
		att.State = model.StateIndexing
		att.Pages = result.Pages
		att.FailureReason = ""
		att.UpdatedAt = now
		replaceAttachment(d, att)
		appendEvent(d, model.Event{
			AttachmentID: id,
			Kind:         "parsed",
			From:         model.StateParsing,
			To:           model.StateIndexing,
			Detail:       fmt.Sprintf("parsed %d page(s)", result.Pages),
			At:           now,
		})
		out = att
		return nil
	})
	if err != nil {
		return model.Attachment{}, err
	}
	return out, parseErr
}

// IndexAttachment marks the parsed index ready for answer/task references.
func (s *Service) IndexAttachment(id string) (model.Attachment, error) {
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
		case model.StateIndexing:
			att.State = model.StateReferencing
			att.UpdatedAt = now
			replaceAttachment(d, att)
			appendEvent(d, model.Event{
				AttachmentID: id,
				Kind:         "indexed",
				From:         model.StateIndexing,
				To:           model.StateReferencing,
				Detail:       "index is ready and accepting references",
				At:           now,
			})
		case model.StateReferencing, model.StateReferenced:
			// Retry is a no-op once the index is exposed.
		default:
			return fmt.Errorf("%w: cannot index from %s", ErrInvalidState, att.State)
		}
		out = att
		return nil
	})
	return out, err
}

func attachmentByID(d *model.AttachmentsDoc, id string) (model.Attachment, bool) {
	for _, att := range d.Attachments {
		if att.ID == id {
			return att, true
		}
	}
	return model.Attachment{}, false
}

func attachmentByOperation(d *model.AttachmentsDoc, operationID string) (model.Attachment, bool) {
	for _, att := range d.Attachments {
		if att.OperationID == operationID {
			return att, true
		}
	}
	return model.Attachment{}, false
}

func replaceAttachment(d *model.AttachmentsDoc, att model.Attachment) {
	for i := range d.Attachments {
		if d.Attachments[i].ID == att.ID {
			d.Attachments[i] = att
			return
		}
	}
}

func appendEvent(d *model.AttachmentsDoc, event model.Event) {
	maxSequence := 0
	for _, existing := range d.Events {
		if existing.Sequence > maxSequence {
			maxSequence = existing.Sequence
		}
	}
	event.Sequence = maxSequence + 1
	d.Events = append(d.Events, event)
}

// recoverLedger rebuilds used quota from the immutable operation ledger
// without charging any operation twice.
func (s *Service) recoverLedger() error {
	return s.store.Update(func(st *store.State) error {
		q := st.Quota()
		seen := map[string]bool{}
		seenAction := map[string]bool{}
		active := map[string]int64{}
		var used int64
		normalized := make([]model.QuotaRecord, 0, len(q.Records))
		for _, rec := range q.Records {
			if seen[rec.ID] {
				continue
			}
			seen[rec.ID] = true
			actionKey := rec.Action + "|" + rec.OperationID
			if seenAction[actionKey] {
				continue
			}
			seenAction[actionKey] = true
			switch rec.Action {
			case "reserve":
				if active[rec.OperationID] == 0 {
					active[rec.OperationID] = rec.Bytes
					used += rec.Bytes
				}
			case "release":
				if amount := active[rec.OperationID]; amount > 0 {
					used -= amount
					delete(active, rec.OperationID)
				}
			case "commit":
				// Reserving already counted the bytes.
			}
			if used < 0 {
				used = 0
			}
			rec.UsedAfter = used
			normalized = append(normalized, rec)
		}
		if q.LimitBytes <= 0 {
			q.LimitBytes = store.DefaultQuotaLimit
		}
		q.Records = normalized
		q.UsedBytes = used
		return nil
	})
}
