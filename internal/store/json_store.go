// Package store 用 JSON 文件持久化实验运行态数据。
//
// 三类数据各自一个 JSON 文件：
//   - experiments.json  实验定义与状态（含已停止实验）
//   - assignments.json  用户分流归属（停止后保留历史归属与结果）
//   - users.json        用户属性快照
//
// 所有写入先落临时文件再 rename 原子替换，避免进程崩溃产生半截 JSON。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"experiment-split/internal/experiment"
)

var ErrNotFound = errors.New("record not found")

type fileData struct {
	Experiments []*experiment.Experiment           `json:"experiments"`
	Assignments map[string][]experiment.Assignment `json:"assignments"`
	Users       map[string]experiment.UserSnapshot `json:"users"`
}

// JSONStore 是基于本地 JSON 文件的线程安全存储。
type JSONStore struct {
	mu   sync.Mutex
	dir  string
	data fileData
}

func NewJSONStore(dir string) (*JSONStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	store := &JSONStore{dir: dir}
	store.data.Assignments = map[string][]experiment.Assignment{}
	store.data.Users = map[string]experiment.UserSnapshot{}
	for name, load := range map[string]func() error{
		"experiments.json": store.loadExperiments,
		"assignments.json": store.loadAssignments,
		"users.json":       store.loadUsers,
	} {
		if err := load(); err != nil {
			return nil, fmt.Errorf("load %s: %w", name, err)
		}
	}
	return store, nil
}

func readJSON(path string, target any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func (s *JSONStore) loadExperiments() error {
	return readJSON(filepath.Join(s.dir, "experiments.json"), &s.data.Experiments)
}

func (s *JSONStore) loadAssignments() error {
	return readJSON(filepath.Join(s.dir, "assignments.json"), &s.data.Assignments)
}

func (s *JSONStore) loadUsers() error {
	return readJSON(filepath.Join(s.dir, "users.json"), &s.data.Users)
}

func atomicWriteJSON(dir, name string, value any) error {
	final := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, name+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	encoder := json.NewEncoder(tmp)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, final)
}
