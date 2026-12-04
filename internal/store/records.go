package store

import (
	"os"
	"path/filepath"
	"sort"

	"entitlementsim/internal/domain"
)

func (s *Store) taskPath(id string) string {
	return filepath.Join(s.root, "tasks", id+".json")
}

func (s *Store) SaveTask(task domain.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.taskPath(task.ID), task)
}

func (s *Store) LoadTask(id string) (domain.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var task domain.Task
	err := readJSON(s.taskPath(id), &task)
	return task, err
}

func (s *Store) ListTasksByAccount(accountID string) ([]domain.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "tasks"))
	if err != nil {
		return nil, err
	}
	tasks := []domain.Task{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		var task domain.Task
		if err := readJSON(filepath.Join(s.root, "tasks", entry.Name()), &task); err != nil {
			return nil, err
		}
		if task.AccountID == accountID {
			tasks = append(tasks, task)
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].StartedAt.Before(tasks[j].StartedAt) })
	return tasks, nil
}

func (s *Store) simulationPath(id string) string {
	return filepath.Join(s.root, "simulations", id+".json")
}

func (s *Store) SaveSimulation(result domain.SimulationResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.simulationPath(result.ID), result)
}

func (s *Store) LoadSimulation(id string) (domain.SimulationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result domain.SimulationResult
	err := readJSON(s.simulationPath(id), &result)
	return result, err
}

func (s *Store) ListSimulations() ([]domain.SimulationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "simulations"))
	if err != nil {
		return nil, err
	}
	results := []domain.SimulationResult{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		var result domain.SimulationResult
		if err := readJSON(filepath.Join(s.root, "simulations", entry.Name()), &result); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	return results, nil
}

func (s *Store) changePath(id string) string {
	return filepath.Join(s.root, "changes", id+".json")
}

func (s *Store) SaveChange(change domain.ChangeRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.changePath(change.ID), change)
}

func (s *Store) LoadChange(id string) (domain.ChangeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var change domain.ChangeRecord
	err := readJSON(s.changePath(id), &change)
	return change, err
}

func (s *Store) ListChanges() ([]domain.ChangeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "changes"))
	if err != nil {
		return nil, err
	}
	changes := []domain.ChangeRecord{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		var change domain.ChangeRecord
		if err := readJSON(filepath.Join(s.root, "changes", entry.Name()), &change); err != nil {
			return nil, err
		}
		changes = append(changes, change)
	}
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].ApprovedAt.After(changes[j].ApprovedAt)
	})
	return changes, nil
}

func (s *Store) ReportPath(simulationID string) string {
	return filepath.Join(s.root, "reports", simulationID+".html")
}
