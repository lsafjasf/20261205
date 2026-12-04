// Package store persists the evaluation report to a JSON archive and allows
// the consistency page to read it back.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"consistencyeval/internal/eval"
)

// ErrNotFound is returned when no archived report exists yet.
var ErrNotFound = errors.New("archived report not found")

// Store is a JSON-file backed report archive.
type Store struct {
	mu       sync.RWMutex
	filePath string
}

// New creates a store rooted at the given artifacts directory.
func New(artifactsDir string) *Store {
	return &Store{filePath: filepath.Join(artifactsDir, "consistency_report.json")}
}

// Path returns the absolute path of the JSON archive.
func (s *Store) Path() string {
	return s.filePath
}

// Save writes the report with indentation so the archive is human readable.
func (s *Store) Save(report *eval.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

// Load reads the archived report back from disk.
func (s *Store) Load() (*eval.Report, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var report eval.Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, err
	}
	return &report, nil
}
