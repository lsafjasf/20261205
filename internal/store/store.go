// Package store persists the matrix document, audit trail and version
// snapshots as plain JSON files on the local filesystem.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"promptmatrix/internal/matrix"
)

const (
	matrixFile    = "matrix.json"
	auditFile     = "audit.json"
	versionsDir   = "versions"
	overridesFile = "mock_overrides.json"
)

// Store is a mutex-guarded JSON file store rooted at Dir.
type Store struct {
	Dir string
	mu  sync.Mutex
}

// Open creates the data directory and loads (or initializes) the matrix.
func Open(dir string) (*Store, *matrix.Matrix, error) {
	if err := os.MkdirAll(filepath.Join(dir, versionsDir), 0o755); err != nil {
		return nil, nil, err
	}
	s := &Store{Dir: dir}
	m, err := s.LoadMatrix()
	if err != nil {
		return nil, nil, err
	}
	return s, m, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.Dir, name) }

// Lock takes the write lock. Callers must pair it with Unlock.
func (s *Store) Lock()   { s.mu.Lock() }
func (s *Store) Unlock() { s.mu.Unlock() }

// LoadMatrix reads the matrix document from disk.
func (s *Store) LoadMatrix() (*matrix.Matrix, error) {
	data, err := os.ReadFile(s.path(matrixFile))
	if os.IsNotExist(err) {
		return &matrix.Matrix{
			Inputs:    []matrix.InputSet{},
			Languages: []string{},
			Models:    []string{},
			Results:   []*matrix.Result{},
		}, nil
	}
	if err != nil {
		return nil, err
	}
	var m matrix.Matrix
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", matrixFile, err)
	}
	if m.Results == nil {
		m.Results = []*matrix.Result{}
	}
	return &m, nil
}

// SaveMatrix writes the matrix document atomically (temp file + rename).
func (s *Store) SaveMatrix(m *matrix.Matrix) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.path(matrixFile), data)
}

// OverridesPath exposes the optional mock override file location.
func (s *Store) OverridesPath() string { return s.path(overridesFile) }

func atomicWrite(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
