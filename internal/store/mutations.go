package store

import (
	"errors"
	"fmt"

	"revieweditor/internal/model"
)

// SampleBound means a sample cannot be deleted because a rubric references it.
var SampleBound = errors.New("sample is bound to a rubric level")

func (s *Store) UpsertTask(t model.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Tasks {
		if s.data.Tasks[i].ID == t.ID {
			s.data.Tasks[i] = t
			return s.persistLocked()
		}
	}
	s.data.Tasks = append(s.data.Tasks, t)
	return s.persistLocked()
}

func (s *Store) UpsertSample(sm model.Sample) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Samples {
		if s.data.Samples[i].ID == sm.ID {
			s.data.Samples[i] = sm
			return s.persistLocked()
		}
	}
	s.data.Samples = append(s.data.Samples, sm)
	return s.persistLocked()
}

// DeleteSample removes a sample. It fails when any rubric level still binds it.
func (s *Store) DeleteSample(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.data.Rubrics {
		for _, d := range r.Dimensions {
			for _, lvl := range d.Levels {
				for _, eid := range lvl.Evidence {
					if eid == id {
						return fmt.Errorf("%w: %s", SampleBound, id)
					}
				}
			}
		}
	}
	for i, sm := range s.data.Samples {
		if sm.ID == id {
			s.data.Samples = append(s.data.Samples[:i], s.data.Samples[i+1:]...)
			for ti := range s.data.Tasks {
				order := s.data.Tasks[ti].SampleOrder
				for oi, sid := range order {
					if sid == id {
						s.data.Tasks[ti].SampleOrder = append(order[:oi], order[oi+1:]...)
						break
					}
				}
			}
			return s.persistLocked()
		}
	}
	return ErrNotFound
}

// UpsertRubric inserts a new rubric draft or replaces an existing draft.
// Published rubrics are immutable and cannot be overwritten.
func (s *Store) UpsertRubric(r model.Rubric) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Rubrics {
		if s.data.Rubrics[i].ID == r.ID {
			if s.data.Rubrics[i].Status == "published" {
				return errors.New("published rubrics are immutable")
			}
			s.data.Rubrics[i] = r
			return s.persistLocked()
		}
	}
	s.data.Rubrics = append(s.data.Rubrics, r)
	return s.persistLocked()
}

// PublishRubric marks a draft as published and links it as the task's current
// rubric. It never mutates an already published rubric.
func (s *Store) PublishRubric(id, publishedAt string) (model.Rubric, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Rubrics {
		r := &s.data.Rubrics[i]
		if r.ID != id {
			continue
		}
		if r.Status == "published" {
			return *r, errors.New("rubric already published")
		}
		r.Status = "published"
		r.PublishedAt = publishedAt
		r.UpdatedAt = publishedAt
		for ti := range s.data.Tasks {
			if s.data.Tasks[ti].ID == r.TaskID {
				s.data.Tasks[ti].CurrentID = r.ID
				s.data.Tasks[ti].UpdatedAt = publishedAt
				break
			}
		}
		if err := s.persistLocked(); err != nil {
			return model.Rubric{}, err
		}
		return *r, nil
	}
	return model.Rubric{}, ErrNotFound
}

// AppendJudgment records a new judgment. Existing judgments are never updated
// or deleted, preserving the full audit history.
func (s *Store) AppendJudgment(j model.Judgment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Judgments = append(s.data.Judgments, j)
	return s.persistLocked()
}

// NextRubricVersion returns the next version number for a task's rubrics.
func (s *Store) NextRubricVersion(taskID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	max := 0
	for _, r := range s.data.Rubrics {
		if r.TaskID == taskID && r.Version > max {
			max = r.Version
		}
	}
	return max + 1
}

// NextJudgmentSeq returns a monotonic sequence for judgment IDs.
func (s *Store) NextJudgmentSeq() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.data.Judgments) + 1
}
