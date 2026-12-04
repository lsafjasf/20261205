// Package store persists human review decisions and invalidated references
// as human-readable JSON files. Writes are serialized and atomic.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"imageannotation/internal/domain"
)

type Paths struct {
	Reviews       string
	Invalidations string
	Runtime       string
}

type Store struct {
	mu            sync.Mutex
	dir           string
	paths         Paths
	now           func() time.Time
	reviews       domain.ReviewsFile
	invalidations domain.InvalidationsFile
	runtime       domain.RuntimeFile
}

func Open(dir string) (*Store, error) {
	return open(dir, time.Now)
}

func open(dir string, now func() time.Time) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录: %w", err)
	}
	s := &Store{
		dir: dir,
		paths: Paths{
			Reviews:       filepath.Join(dir, "reviews.json"),
			Invalidations: filepath.Join(dir, "invalidations.json"),
			Runtime:       filepath.Join(dir, "runtime.json"),
		},
		now: now,
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Paths() Paths {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paths
}

func (s *Store) load() error {
	s.reviews = domain.ReviewsFile{SchemaVersion: domain.SchemaVersion, Records: []domain.ManualRecord{}}
	s.invalidations = domain.InvalidationsFile{SchemaVersion: domain.SchemaVersion, Records: []domain.InvalidationRecord{}}
	s.runtime = domain.RuntimeFile{
		SchemaVersion:   domain.SchemaVersion,
		ActiveVersions:  map[string]string{},
		RecognitionRuns: map[string]map[string]int{},
	}
	var err error
	if s.reviews, err = s.readReviews(); err != nil {
		return err
	}
	if s.invalidations, err = s.readInvalidations(); err != nil {
		return err
	}
	if s.runtime, err = s.readRuntime(); err != nil {
		return err
	}
	if s.runtime.ActiveVersions == nil {
		s.runtime.ActiveVersions = map[string]string{}
	}
	if s.runtime.RecognitionRuns == nil {
		s.runtime.RecognitionRuns = map[string]map[string]int{}
	}
	return nil
}

func (s *Store) readReviews() (domain.ReviewsFile, error) {
	var value domain.ReviewsFile
	err := readJSONFile(s.paths.Reviews, &value)
	if errors.Is(err, os.ErrNotExist) {
		value = domain.ReviewsFile{SchemaVersion: domain.SchemaVersion, UpdatedAt: s.now().UTC(), Records: []domain.ManualRecord{}}
		return value, writeJSON(s.paths.Reviews, value)
	}
	if err != nil {
		return value, fmt.Errorf("读取 %s: %w", s.paths.Reviews, err)
	}
	if value.Records == nil {
		value.Records = []domain.ManualRecord{}
	}
	return value, nil
}

func (s *Store) readInvalidations() (domain.InvalidationsFile, error) {
	var value domain.InvalidationsFile
	err := readJSONFile(s.paths.Invalidations, &value)
	if errors.Is(err, os.ErrNotExist) {
		value = domain.InvalidationsFile{SchemaVersion: domain.SchemaVersion, UpdatedAt: s.now().UTC(), Records: []domain.InvalidationRecord{}}
		return value, writeJSON(s.paths.Invalidations, value)
	}
	if err != nil {
		return value, fmt.Errorf("读取 %s: %w", s.paths.Invalidations, err)
	}
	if value.Records == nil {
		value.Records = []domain.InvalidationRecord{}
	}
	return value, nil
}

func (s *Store) readRuntime() (domain.RuntimeFile, error) {
	var value domain.RuntimeFile
	err := readJSONFile(s.paths.Runtime, &value)
	if errors.Is(err, os.ErrNotExist) {
		value = domain.RuntimeFile{
			SchemaVersion:   domain.SchemaVersion,
			UpdatedAt:       s.now().UTC(),
			ActiveVersions:  map[string]string{},
			RecognitionRuns: map[string]map[string]int{},
		}
		return value, writeJSON(s.paths.Runtime, value)
	}
	if err != nil {
		return value, fmt.Errorf("读取 %s: %w", s.paths.Runtime, err)
	}
	return value, nil
}

func readJSONFile(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("解析 JSON: %w", err)
	}
	return nil
}
