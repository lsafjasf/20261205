package tutorial

import (
	"fmt"
	"sync"
	"time"

	"consentflow/internal/jsonfs"
)

// stateFileName is deliberately different from the consent store file.
// Tutorial progress and real authorization never share a JSON document.
const stateFileName = "tutorial-state.json"

// Progress captures how far one user has gotten through one feature's
// tutorial. It contains no grant or permission fields on purpose.
type Progress struct {
	ViewedPages  []string  `json:"viewedPages,omitempty"`
	Completed    bool      `json:"completed"`
	Deferred     bool      `json:"deferred"`
	LastViewedAt time.Time `json:"lastViewedAt,omitzero"`
	CompletedAt  time.Time `json:"completedAt,omitzero"`
	DeferredAt   time.Time `json:"deferredAt,omitzero"`
}

type fileFormat struct {
	Version  int                 `json:"version"`
	Progress map[string]Progress `json:"progress"`
}

// Store persists tutorial reading progress only.
type Store struct {
	mu       sync.RWMutex
	fs       *jsonfs.Store
	progress map[string]Progress
}

// OpenStore loads tutorial state from dir. The directory may be the
// same one used by the consent store; the file names never overlap.
func OpenStore(dir string) (*Store, error) {
	fsStore, err := jsonfs.OpenStore(dir)
	if err != nil {
		return nil, err
	}
	store := &Store{fs: fsStore, progress: map[string]Progress{}}

	var onDisk fileFormat
	if err := fsStore.Load(stateFileName, &onDisk); err != nil {
		fsStore.Close()
		return nil, err
	}
	if onDisk.Version != 0 && onDisk.Version != 1 {
		fsStore.Close()
		return nil, fmt.Errorf("tutorial: unsupported file version %d", onDisk.Version)
	}
	store.progress = onDisk.Progress
	if store.progress == nil {
		store.progress = map[string]Progress{}
	}
	return store, nil
}

// Close releases the underlying os.Root handle.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fs.Close()
}

// RecordView marks a tutorial page as read. This never grants anything.
func (s *Store) RecordView(featureID, pageID string, now time.Time) error {
	if featureID == "" || pageID == "" {
		return fmt.Errorf("tutorial: feature id and page id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	progress := s.progress[featureID]
	for _, seen := range progress.ViewedPages {
		if seen == pageID {
			progress.LastViewedAt = now.UTC()
			s.progress[featureID] = progress
			return s.persistLocked()
		}
	}
	progress.ViewedPages = append(progress.ViewedPages, pageID)
	progress.LastViewedAt = now.UTC()
	s.progress[featureID] = progress
	return s.persistLocked()
}

// MarkCompleted records that the explanation material was finished.
// Completion is a reading signal only; callers must still require
// explicit consent before treating a target as authorized.
func (s *Store) MarkCompleted(featureID string, now time.Time) error {
	if featureID == "" {
		return fmt.Errorf("tutorial: feature id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	progress := s.progress[featureID]
	progress.Completed = true
	progress.CompletedAt = now.UTC()
	s.progress[featureID] = progress
	return s.persistLocked()
}

// Defer records "set up later": the tutorial is dismissed without any
// authorization being implied or stored by this package.
func (s *Store) Defer(featureID string, now time.Time) error {
	if featureID == "" {
		return fmt.Errorf("tutorial: feature id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	progress := s.progress[featureID]
	progress.Deferred = true
	progress.DeferredAt = now.UTC()
	s.progress[featureID] = progress
	return s.persistLocked()
}

// Progress returns the recorded tutorial state for a feature.
func (s *Store) Progress(featureID string) Progress {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.progress[featureID]
}

// IsCompleted reports whether the tutorial was read to completion.
// It must never be consulted as an authorization signal.
func (s *Store) IsCompleted(featureID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.progress[featureID].Completed
}

func (s *Store) persistLocked() error {
	onDisk := fileFormat{Version: 1, Progress: s.progress}
	return s.fs.WriteAtomically(stateFileName, onDisk)
}
