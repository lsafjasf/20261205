package store

import (
	"fmt"

	"experiment-split/internal/experiment"
)

// Dir 返回 JSON 持久化目录。
func (s *JSONStore) Dir() string {
	return s.dir
}

// ListExperiments 返回全部实验（含已停止）的副本。
func (s *JSONStore) ListExperiments() []*experiment.Experiment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*experiment.Experiment, len(s.data.Experiments))
	copy(out, s.data.Experiments)
	return out
}

// GetExperiment 按 ID 查找实验。
func (s *JSONStore) GetExperiment(id string) (*experiment.Experiment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, exp := range s.data.Experiments {
		if exp.ID == id {
			copy := *exp
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("%w: experiment %q", ErrNotFound, id)
}

// UpsertExperiment 新建或更新实验定义并持久化。
func (s *JSONStore) UpsertExperiment(in *experiment.Experiment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, existing := range s.data.Experiments {
		if existing.ID == in.ID {
			s.data.Experiments[i] = in
			return s.persistExperimentsLocked()
		}
	}
	s.data.Experiments = append(s.data.Experiments, in)
	return s.persistExperimentsLocked()
}

// Assignments 返回某用户的全部分流归属副本。
func (s *JSONStore) Assignments(userID string) []experiment.Assignment {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing := s.data.Assignments[userID]
	out := make([]experiment.Assignment, len(existing))
	copy(out, existing)
	return out
}

// AllAssignments 返回所有用户的分流归属副本。
func (s *JSONStore) AllAssignments() map[string][]experiment.Assignment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string][]experiment.Assignment, len(s.data.Assignments))
	for userID, items := range s.data.Assignments {
		dup := make([]experiment.Assignment, len(items))
		copy(dup, items)
		out[userID] = dup
	}
	return out
}

// SaveAssignments 整体替换某用户的归属并持久化。
func (s *JSONStore) SaveAssignments(userID string, items []experiment.Assignment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Assignments[userID] = items
	return s.persistAssignmentsLocked()
}

// UserSnapshot 读取用户属性快照。
func (s *JSONStore) UserSnapshot(userID string) (experiment.UserSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot, ok := s.data.Users[userID]
	if !ok {
		return experiment.UserSnapshot{}, fmt.Errorf("%w: user %q", ErrNotFound, userID)
	}
	snapshot.Attrs = cloneAttrs(snapshot.Attrs)
	return snapshot, nil
}

// SaveUserSnapshot 写入用户属性快照并持久化。
func (s *JSONStore) SaveUserSnapshot(snapshot experiment.UserSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot.Attrs = cloneAttrs(snapshot.Attrs)
	s.data.Users[snapshot.UserID] = snapshot
	return s.persistUsersLocked()
}

func cloneAttrs(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func (s *JSONStore) persistExperimentsLocked() error {
	return atomicWriteJSON(s.dir, "experiments.json", s.data.Experiments)
}

func (s *JSONStore) persistAssignmentsLocked() error {
	return atomicWriteJSON(s.dir, "assignments.json", s.data.Assignments)
}

func (s *JSONStore) persistUsersLocked() error {
	return atomicWriteJSON(s.dir, "users.json", s.data.Users)
}
