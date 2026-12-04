// Package store persists scoring results to a JSON file. Records are
// append-only: re-scoring under a new rule version adds a record and
// never rewrites or deletes old ones.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"trajectory-scorer/internal/model"
)

// Store is a JSON-file-backed, append-only result log.
type Store struct {
	mu      sync.Mutex
	path    string
	results []model.ScoreResult
}

// Open loads (or initializes) the results file at path.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("read results: %w", err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.results); err != nil {
			return nil, fmt.Errorf("parse results %s: %w", path, err)
		}
	}
	return s, nil
}

// Append persists a new scoring result, keeping all previous records.
func (s *Store) Append(r model.ScoreResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.results = append(s.results, r)
	return s.flushLocked()
}

func (s *Store) flushLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.results, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Query returns results filtered by trajectory id and/or rule version.
// Empty filters match everything. Results are returned oldest-first so
// version history stays visible.
func (s *Store) Query(trajectoryID, ruleVersion string) []model.ScoreResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []model.ScoreResult
	for _, r := range s.results {
		if trajectoryID != "" && r.TrajectoryID != trajectoryID {
			continue
		}
		if ruleVersion != "" && r.RuleVersion != ruleVersion {
			continue
		}
		out = append(out, r)
	}
	return out
}

// All returns every stored result.
func (s *Store) All() []model.ScoreResult { return s.Query("", "") }
