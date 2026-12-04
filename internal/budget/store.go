package budget

import (
	"contextbudget/internal/tokens"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Store 负责把状态原子持久化到 JSON 文件，所有写操作互斥。
type Store struct {
	path string
	mu   fileLocker
}

// NewStore 指定状态 JSON 文件路径。
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Path 返回持久化文件位置。
func (s *Store) Path() string { return s.path }

// Load 读取状态；文件不存在时用种子状态初始化并落盘。
func (s *Store) Load(c tokens.Counter) (*State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		st := InitialState(c)
		if err := writeFile(s.path, st); err != nil {
			return nil, err
		}
		return st, nil
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	if st.Version == 0 || len(st.Blocks) == 0 {
		return nil, errors.New("状态文件版本或预算块数据无效")
	}
	return &st, nil
}

// Save 将当前状态写回 JSON 文件（临时文件 + rename 原子替换）。
func (s *Store) Save(st *State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeFile(s.path, st)
}

func writeFile(path string, st *State) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
