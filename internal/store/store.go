package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"entitlementsim/internal/domain"
)

type Store struct {
	root string
	mu   sync.Mutex
}

func New(root string) *Store {
	return &Store{root: root}
}

func (s *Store) Root() string { return s.root }

func (s *Store) Ensure() error {
	dirs := []string{
		filepath.Join(s.root, "accounts"),
		filepath.Join(s.root, "snapshots"),
		filepath.Join(s.root, "tasks"),
		filepath.Join(s.root, "simulations"),
		filepath.Join(s.root, "changes"),
		filepath.Join(s.root, "reports"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", dir, err)
		}
	}
	return nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 JSON 失败: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("原子替换文件失败: %w", err)
	}
	return nil
}

func readJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, value); err != nil {
		return fmt.Errorf("解析 JSON 文件 %s 失败: %w", path, err)
	}
	return nil
}

func (s *Store) AccountPath(accountID string) string {
	return filepath.Join(s.root, "accounts", accountID+".json")
}

func (s *Store) SaveAccount(account domain.AccountState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.AccountPath(account.AccountID), account)
}

func (s *Store) LoadAccount(accountID string) (domain.AccountState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var account domain.AccountState
	if err := readJSON(s.AccountPath(accountID), &account); err != nil {
		return domain.AccountState{}, err
	}
	return account, nil
}

func (s *Store) SaveSnapshot(snapshot domain.Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.root, "snapshots", snapshot.ID+".json")
	return writeJSON(path, snapshot)
}

func (s *Store) LoadSnapshotsByTask(taskID string) ([]domain.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "snapshots"))
	if err != nil {
		return nil, err
	}
	result := []domain.Snapshot{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		var snapshot domain.Snapshot
		if err := readJSON(filepath.Join(s.root, "snapshots", entry.Name()), &snapshot); err != nil {
			return nil, err
		}
		if snapshot.TaskID == taskID {
			result = append(result, snapshot)
		}
	}
	return result, nil
}
