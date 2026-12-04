package retention

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type Option func(*Service)

func WithClock(now func() time.Time) Option {
	return func(service *Service) {
		if now != nil {
			service.now = now
		}
	}
}

// Service serializes all retention mutations so JSON files and the cache mock
// remain consistent within a process.
type Service struct {
	mu       sync.Mutex
	fs       *fileStore
	cache    *cacheMock
	now      func() time.Time
	policy   Policy
	records  []Record
	holds    []LegalHold
	batches  []DeletionBatch
	auditSeq int64
}

func NewService(dataDir string, options ...Option) (*Service, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, invalidError("data directory is required")
	}
	service := &Service{
		fs:  newFileStore(dataDir),
		now: time.Now,
	}
	for _, option := range options {
		option(service)
	}
	if err := service.fs.init(); err != nil {
		return nil, err
	}
	policy, err := service.fs.loadPolicy()
	if err != nil {
		return nil, err
	}
	records, err := service.fs.loadRecords()
	if err != nil {
		return nil, err
	}
	holds, err := service.fs.loadHolds()
	if err != nil {
		return nil, err
	}
	batches, err := service.fs.loadBatches()
	if err != nil {
		return nil, err
	}
	lastSeq, err := service.fs.lastAuditSeq()
	if err != nil {
		return nil, err
	}
	service.policy = policy
	service.records = records
	service.holds = holds
	service.batches = batches
	service.auditSeq = lastSeq
	service.cache = newCacheMock(service.fs.cachePath, service.now)
	if err := ensureCacheFile(service.fs.cachePath); err != nil {
		return nil, err
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if err := service.emitAudit("service_started", "system", "success", AuditEvent{}); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *Service) Policy() Policy {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.policy
}

func (s *Service) UpdatePolicy(patch PolicyPatch, actor string) (Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "api"
	}
	updated := s.policy.Apply(patch)
	if err := updated.Validate(); err != nil {
		return Policy{}, invalidError(err.Error())
	}

	nextRecords := make([]Record, len(s.records))
	copy(nextRecords, s.records)
	for index, record := range nextRecords {
		if record.Status != RecordActive {
			continue
		}
		expiry, err := updated.Expiry(record.Kind, record.CreatedAt)
		if err != nil {
			return Policy{}, invalidError(err.Error())
		}
		nextRecords[index].ExpiresAt = expiry
		nextRecords[index].RetentionDays, _ = updated.DaysFor(record.Kind)
	}
	if err := s.fs.saveRecords(nextRecords); err != nil {
		return Policy{}, err
	}
	if err := s.fs.savePolicy(updated); err != nil {
		return Policy{}, err
	}
	s.records = nextRecords
	s.policy = updated
	if err := s.emitAudit("policy_updated", actor, "success", AuditEvent{
		Details: map[string]any{
			"session_days":     updated.SessionDays,
			"prompt_days":      updated.PromptDays,
			"attachment_days":  updated.AttachmentDays,
			"eval_sample_days": updated.EvalSampleDays,
			"batch_size":       updated.BatchSize,
		},
	}); err != nil {
		return Policy{}, err
	}
	return updated, nil
}

func (s *Service) CreateRecord(request CreateRecordRequest, actor string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "api"
	}
	kind := request.Kind
	if !isValidKind(kind) {
		return Record{}, invalidError("kind must be session, prompt, attachment, or eval_sample")
	}
	createdAt, err := parseTime(request.CreatedAt, s.now())
	if err != nil {
		return Record{}, invalidError("created_at must be RFC3339 or YYYY-MM-DD")
	}
	expiresAt, err := s.policy.Expiry(kind, createdAt)
	if err != nil {
		return Record{}, invalidError(err.Error())
	}
	retentionDays, _ := s.policy.DaysFor(kind)
	id := strings.TrimSpace(request.ID)
	if id == "" {
		id, err = newID("rec")
		if err != nil {
			return Record{}, err
		}
	}
	for _, record := range s.records {
		if record.ID == id {
			return Record{}, conflictError(fmt.Sprintf("record %q already exists", id))
		}
	}
	metadata := cloneStringMap(request.Metadata)
	record := Record{
		ID:            id,
		Kind:          kind,
		SubjectID:     strings.TrimSpace(request.SubjectID),
		CreatedAt:     createdAt,
		ExpiresAt:     expiresAt,
		RetentionDays: retentionDays,
		Content:       request.Content,
		Metadata:      metadata,
		Status:        RecordActive,
	}
	nextRecords := append(append([]Record{}, s.records...), record)
	if err := s.fs.saveRecords(nextRecords); err != nil {
		return Record{}, err
	}
	if err := s.cache.seed(record); err != nil {
		if rollbackErr := s.fs.saveRecords(s.records); rollbackErr != nil {
			return Record{}, errors.Join(err, fmt.Errorf("rollback record: %w", rollbackErr))
		}
		return Record{}, err
	}
	s.records = nextRecords
	if err := s.emitAudit("record_created", actor, "success", AuditEvent{
		RecordIDs: []string{record.ID},
		Details: map[string]any{
			"kind":           record.Kind,
			"expires_at":     record.ExpiresAt,
			"retention_days": record.RetentionDays,
		},
	}); err != nil {
		return Record{}, err
	}
	return cloneRecord(record), nil
}

func (s *Service) Records() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := make([]Record, len(s.records))
	for index, record := range s.records {
		records[index] = cloneRecord(record)
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].CreatedAt.After(records[j].CreatedAt)
	})
	return records
}

func (s *Service) Record(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, record := range s.records {
		if record.ID == id {
			return cloneRecord(record), nil
		}
	}
	return Record{}, notFoundError(fmt.Sprintf("record %q not found", id))
}

func (s *Service) emitAudit(action, actor, outcome string, event AuditEvent) error {
	s.auditSeq++
	event.Seq = s.auditSeq
	event.At = s.now().UTC()
	event.Action = action
	event.Actor = actor
	event.Outcome = outcome
	if event.ID == "" {
		id, err := newID("audit")
		if err != nil {
			return err
		}
		event.ID = id
	}
	if err := s.fs.appendAudit(event); err != nil {
		return err
	}
	return nil
}

func cloneRecord(record Record) Record {
	record.Metadata = cloneStringMap(record.Metadata)
	return record
}

func cloneStringMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	cloned := make(map[string]string, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func parseTime(value string, fallback time.Time) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback.UTC(), nil
	}
	formats := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"}
	for _, format := range formats {
		parsed, err := time.Parse(format, value)
		if err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse timestamp %q", value)
}
