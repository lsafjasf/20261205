package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"attachmentlifecycle/internal/model"
)

const DefaultQuotaLimit int64 = 8 * 1024 * 1024

// Store owns the three JSON documents. All callers are serialized by Service;
// the mutex here also protects direct test access.
type Store struct {
	mu   sync.RWMutex
	dir  string
	data data
}

// Snapshot is a deep copy of all persisted documents.
type Snapshot struct {
	Attachments model.AttachmentsDoc
	References  model.ReferencesDoc
	Quota       model.QuotaDoc
}

// State is supplied to Update. Mutations are committed only when fn returns
// nil and all three JSON files have been written.
type State struct {
	data data
}

func (s *State) Attachments() *model.AttachmentsDoc { return &s.data.attachments }
func (s *State) References() *model.ReferencesDoc   { return &s.data.references }
func (s *State) Quota() *model.QuotaDoc             { return &s.data.quota }

type data struct {
	attachments model.AttachmentsDoc
	references  model.ReferencesDoc
	quota       model.QuotaDoc
}

// Open loads the store. Missing files are initialized and written immediately.
func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("store directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create store directory: %w", err)
	}
	s := &Store{dir: dir}
	if err := s.reload(); err != nil {
		return nil, err
	}
	if err := s.SaveAll(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) reload() error {
	s.data = data{
		attachments: model.AttachmentsDoc{
			Attachments: []model.Attachment{},
			Events:      []model.Event{},
		},
		references: model.ReferencesDoc{
			References: []model.Reference{},
			Checks:     []model.ReferenceCheck{},
		},
		quota: model.QuotaDoc{
			LimitBytes: DefaultQuotaLimit,
			Records:    []model.QuotaRecord{},
		},
	}
	if err := readJSON(filepath.Join(s.dir, "attachments.json"), &s.data.attachments); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, "references.json"), &s.data.references); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, "quota.json"), &s.data.quota); err != nil {
		return err
	}
	if s.data.attachments.Attachments == nil {
		s.data.attachments.Attachments = []model.Attachment{}
	}
	if s.data.attachments.Events == nil {
		s.data.attachments.Events = []model.Event{}
	}
	if s.data.references.References == nil {
		s.data.references.References = []model.Reference{}
	}
	if s.data.references.Checks == nil {
		s.data.references.Checks = []model.ReferenceCheck{}
	}
	if s.data.quota.Records == nil {
		s.data.quota.Records = []model.QuotaRecord{}
	}
	if s.data.quota.LimitBytes <= 0 {
		s.data.quota.LimitBytes = DefaultQuotaLimit
	}
	return nil
}

func readJSON(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return nil
}

// Snapshot returns a deep copy so HTTP handlers cannot mutate live state.
func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return snapshotData(s.data)
}

// Docs returns all persisted documents without sharing mutable slices.
func (s *Store) Docs() (model.AttachmentsDoc, model.ReferencesDoc, model.QuotaDoc) {
	snap := s.Snapshot()
	return snap.Attachments, snap.References, snap.Quota
}

// Attachments returns a deep copy of attachment and event data.
func (s *Store) Attachments() model.AttachmentsDoc {
	return s.Snapshot().Attachments
}

// References returns a deep copy of live references and check history.
func (s *Store) References() model.ReferencesDoc {
	return s.Snapshot().References
}

// Quota returns a deep copy of the quota ledger.
func (s *Store) Quota() model.QuotaDoc {
	return s.Snapshot().Quota
}

// Update serializes one mutation and persists all three documents.
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := stateFromData(&s.data)
	if err := fn(st); err != nil {
		return err
	}
	s.data = st.dataCopy()
	return s.saveAllLocked()
}

// SaveAll persists the current in-memory state atomically per document.
func (s *Store) SaveAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveAllLocked()
}

// Reload discards in-memory mutations and re-reads all documents.
func (s *Store) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reload()
}

func (s *Store) saveAllLocked() error {
	d := &s.data
	if err := writeJSON(filepath.Join(s.dir, "attachments.json"), d.attachments); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, "references.json"), d.references); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, "quota.json"), d.quota); err != nil {
		return err
	}
	return nil
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", filepath.Base(path), err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", filepath.Base(path), err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", filepath.Base(path), err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("chmod %s: %w", filepath.Base(path), err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	return nil
}

func cloneData(in data) data {
	return data{
		attachments: cloneAttachments(in.attachments),
		references:  cloneReferences(in.references),
		quota:       cloneQuota(in.quota),
	}
}

func snapshotData(in data) Snapshot {
	cloned := cloneData(in)
	return Snapshot{
		Attachments: cloned.attachments,
		References:  cloned.references,
		Quota:       cloned.quota,
	}
}

func cloneAttachments(in model.AttachmentsDoc) model.AttachmentsDoc {
	out := model.AttachmentsDoc{
		Attachments: make([]model.Attachment, len(in.Attachments)),
		Events:      make([]model.Event, len(in.Events)),
	}
	copy(out.Attachments, in.Attachments)
	copy(out.Events, in.Events)
	return out
}

func cloneReferences(in model.ReferencesDoc) model.ReferencesDoc {
	out := model.ReferencesDoc{
		References: make([]model.Reference, len(in.References)),
		Checks:     make([]model.ReferenceCheck, len(in.Checks)),
	}
	copy(out.References, in.References)
	for i, check := range in.Checks {
		out.Checks[i] = check
		out.Checks[i].References = make([]model.Reference, len(check.References))
		copy(out.Checks[i].References, check.References)
	}
	return out
}

func cloneQuota(in model.QuotaDoc) model.QuotaDoc {
	out := in
	out.Records = make([]model.QuotaRecord, len(in.Records))
	copy(out.Records, in.Records)
	return out
}

func stateFromData(d *data) *State {
	return &State{data: cloneData(*d)}
}

func (s *State) dataCopy() data {
	return cloneData(s.data)
}
