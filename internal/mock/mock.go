// Package mock loads recorded agent trajectories (tool calls and final
// answers) from local JSON files. The scorer never calls a live model.
package mock

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"trajectory-scorer/internal/model"
)

// Store serves trajectories recorded in local mock files.
type Store struct {
	trajectories map[string]model.Trajectory
	order        []string
}

// Load reads every *.json file in dir as a trajectory set.
func Load(dir string) (*Store, error) {
	s := &Store{trajectories: map[string]model.Trajectory{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read mock dir: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		var list []model.Trajectory
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("parse %s: %w", e.Name(), err)
		}
		for _, t := range list {
			if t.ID == "" {
				return nil, fmt.Errorf("%s: trajectory missing id", e.Name())
			}
			if _, dup := s.trajectories[t.ID]; dup {
				return nil, fmt.Errorf("duplicate trajectory id %q", t.ID)
			}
			s.trajectories[t.ID] = t
			s.order = append(s.order, t.ID)
		}
	}
	return s, nil
}

// Get returns one trajectory by id.
func (s *Store) Get(id string) (model.Trajectory, bool) {
	t, ok := s.trajectories[id]
	return t, ok
}

// List returns all trajectories in load order.
func (s *Store) List() []model.Trajectory {
	out := make([]model.Trajectory, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.trajectories[id])
	}
	return out
}
