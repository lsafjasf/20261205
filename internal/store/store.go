// Package store persists tasks, samples, rubrics and judgments in a single
// JSON file. All mutations go through atomic write-and-rename so the file is
// never left half-written. Judgments are append-only: there is no update or
// delete method for them.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"revieweditor/internal/model"
)

var ErrNotFound = errors.New("record not found")

type Store struct {
	mu   sync.RWMutex
	path string
	data model.StoreFile
}

// Load reads the JSON file at path. A missing file yields an empty store;
// data is materialized on the first Save call.
func Load(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, err
	}
	return s, nil
}

// snapshot must be called with at least a read lock held.
func (s *Store) snapshot() model.StoreFile {
	cp := s.data
	cp.Tasks = append([]model.Task(nil), s.data.Tasks...)
	cp.Samples = append([]model.Sample(nil), s.data.Samples...)
	cp.Rubrics = append([]model.Rubric(nil), s.data.Rubrics...)
	cp.Judgments = append([]model.Judgment(nil), s.data.Judgments...)
	return cp
}

func (s *Store) Snapshot() model.StoreFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot()
}

// persist writes the store atomically. Caller holds the write lock.
func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) Tasks() []model.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Task(nil), s.data.Tasks...)
}

func (s *Store) Samples() []model.Sample {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Sample(nil), s.data.Samples...)
}

func (s *Store) Rubrics() []model.Rubric {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Rubric(nil), s.data.Rubrics...)
}

func (s *Store) Judgments() []model.Judgment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Judgment(nil), s.data.Judgments...)
}

func (s *Store) GetTask(id string) (model.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.data.Tasks {
		if t.ID == id {
			return t, nil
		}
	}
	return model.Task{}, ErrNotFound
}

func (s *Store) GetSample(id string) (model.Sample, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sm := range s.data.Samples {
		if sm.ID == id {
			return sm, nil
		}
	}
	return model.Sample{}, ErrNotFound
}

func (s *Store) GetRubric(id string) (model.Rubric, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.data.Rubrics {
		if r.ID == id {
			return r, nil
		}
	}
	return model.Rubric{}, ErrNotFound
}

func (s *Store) GetJudgment(sampleID, rubricID string) (model.Judgment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, j := range s.data.Judgments {
		if j.SampleID == sampleID && j.RubricID == rubricID {
			return j, nil
		}
	}
	return model.Judgment{}, ErrNotFound
}

// RubricsByTask returns rubrics for a task ordered by ascending version.
func (s *Store) RubricsByTask(taskID string) []model.Rubric {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []model.Rubric
	for _, r := range s.data.Rubrics {
		if r.TaskID == taskID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}

// JudgmentsByRubric returns all historical judgments recorded for rubricID.
func (s *Store) JudgmentsByRubric(rubricID string) []model.Judgment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []model.Judgment
	for _, j := range s.data.Judgments {
		if j.RubricID == rubricID {
			out = append(out, j)
		}
	}
	return out
}
