package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"multimodal-upload/internal/model"
)

// StateFile is the JSON document holding attachments, corruption
// locations and retry status across restarts.
type StateFile struct {
	Version     int                          `json:"version"`
	UpdatedAt   string                       `json:"updatedAt"`
	Attachments map[string]*model.Attachment `json:"attachments"`
	Batches     map[string][]string          `json:"batches"`
}

// StateStore persists attachment state as JSON with an in-process lock
// and atomic file replacement.
type StateStore struct {
	mu   sync.RWMutex
	path string
	data StateFile
}

// NewStateStore loads (or initializes) the JSON state file.
func NewStateStore(base string) (*StateStore, error) {
	if err := os.MkdirAll(base, 0o750); err != nil {
		return nil, err
	}
	store := &StateStore{
		path: filepath.Join(base, "state.json"),
		data: StateFile{
			Version:     1,
			Attachments: map[string]*model.Attachment{},
			Batches:     map[string][]string{},
		},
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *StateStore) load() error {
	raw, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return s.persistLocked()
	}
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return s.persistLocked()
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return fmt.Errorf("状态文件损坏: %w", err)
	}
	if s.data.Attachments == nil {
		s.data.Attachments = map[string]*model.Attachment{}
	}
	return nil
}

// Put inserts or replaces one attachment and persists immediately.
func (s *StateStore) Put(att *model.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Attachments[att.ID] = att
	s.data.Batches[att.BatchID] = appendUnique(s.data.Batches[att.BatchID], att.ID)
	return s.persistLocked()
}

// Get returns a copy of one attachment.
func (s *StateStore) Get(id string) (*model.Attachment, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	att, ok := s.data.Attachments[id]
	if !ok {
		return nil, false
	}
	copied := *att
	return &copied, true
}

// Update mutates one attachment under the write lock and persists.
func (s *StateStore) Update(id string, mutate func(*model.Attachment)) (*model.Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	att, ok := s.data.Attachments[id]
	if !ok {
		return nil, fmt.Errorf("附件不存在: %s", id)
	}
	mutate(att)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	copied := *att
	return &copied, nil
}

// ListBatch returns attachments belonging to one upload batch.
func (s *StateStore) ListBatch(batchID string) []*model.Attachment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.data.Batches[batchID]
	out := make([]*model.Attachment, 0, len(ids))
	for _, id := range ids {
		if att, ok := s.data.Attachments[id]; ok {
			copied := *att
			out = append(out, &copied)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

// List returns all attachments, newest first.
func (s *StateStore) List() []*model.Attachment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Attachment, 0, len(s.data.Attachments))
	for _, att := range s.data.Attachments {
		copied := *att
		out = append(out, &copied)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}
