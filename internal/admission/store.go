package admission

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store persists admission state as JSON files under a directory.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

func readJSON[T any](path string, out *T) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) LoadSuppliers() ([]Supplier, error) {
	var v []Supplier
	return v, readJSON(s.path("suppliers.json"), &v)
}

func (s *Store) SaveSuppliers(v []Supplier) error {
	return writeJSON(s.path("suppliers.json"), v)
}

func (s *Store) LoadReviews() ([]Review, error) {
	var v []Review
	return v, readJSON(s.path("reviews.json"), &v)
}

func (s *Store) SaveReviews(v []Review) error {
	return writeJSON(s.path("reviews.json"), v)
}

func (s *Store) LoadExceptions() ([]Exception, error) {
	var v []Exception
	return v, readJSON(s.path("exceptions.json"), &v)
}

func (s *Store) SaveExceptions(v []Exception) error {
	return writeJSON(s.path("exceptions.json"), v)
}

func (s *Store) LoadMissingEvidence() ([]MissingEvidence, error) {
	var v []MissingEvidence
	return v, readJSON(s.path("missing_evidence.json"), &v)
}

func (s *Store) SaveMissingEvidence(v []MissingEvidence) error {
	return writeJSON(s.path("missing_evidence.json"), v)
}

// Lock serializes read-modify-write cycles across the store.
func (s *Store) Lock() func() {
	s.mu.Lock()
	return s.mu.Unlock
}

var ErrNotFound = errors.New("not found")

func findReview(reviews []Review, id string) (int, error) {
	for i, r := range reviews {
		if r.ID == id {
			return i, nil
		}
	}
	return -1, fmt.Errorf("review %s: %w", id, ErrNotFound)
}

func findSupplier(suppliers []Supplier, id string) (int, error) {
	for i, s := range suppliers {
		if s.ID == id {
			return i, nil
		}
	}
	return -1, fmt.Errorf("supplier %s: %w", id, ErrNotFound)
}
