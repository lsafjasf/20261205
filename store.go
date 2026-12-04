package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Store 将原始结果与派生视图(筛选+标记)分别持久化为 JSON 文件。
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) (*Store, error) {
	for _, sub := range []string{"results", "views"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{dir: dir}, nil
}

var ErrNotFound = errors.New("not found")

func writeJSONFile(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSONFile(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func (s *Store) resultPath(id string) string {
	return filepath.Join(s.dir, "results", id+".json")
}

func (s *Store) viewPath(id string) string {
	return filepath.Join(s.dir, "views", id+".json")
}

func (s *Store) SaveResult(r *ToolResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONFile(s.resultPath(r.ID), r)
}

func (s *Store) GetResult(id string) (*ToolResult, error) {
	var r ToolResult
	if err := readJSONFile(s.resultPath(id), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) ListResults() ([]*ToolResult, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, "results"))
	if err != nil {
		return nil, err
	}
	var out []*ToolResult
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		var r ToolResult
		if err := readJSONFile(s.resultPath(e.Name()[:len(e.Name())-5]), &r); err == nil {
			out = append(out, &r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) SaveView(v *DerivedView) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONFile(s.viewPath(v.ID), v)
}

func (s *Store) GetView(id string) (*DerivedView, error) {
	var v DerivedView
	if err := readJSONFile(s.viewPath(id), &v); err != nil {
		return nil, err
	}
	if v.Marks == nil {
		v.Marks = map[string]Mark{}
	}
	return &v, nil
}

func (s *Store) ListViews() ([]*DerivedView, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, "views"))
	if err != nil {
		return nil, err
	}
	var out []*DerivedView
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		v, err := s.GetView(e.Name()[:len(e.Name())-5])
		if err == nil {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) ListViewsForResult(resultID string) ([]*DerivedView, error) {
	all, err := s.ListViews()
	if err != nil {
		return nil, err
	}
	var out []*DerivedView
	for _, v := range all {
		if v.ResultID == resultID {
			out = append(out, v)
		}
	}
	return out, nil
}

func newID(prefix string) string {
	return fmt.Sprintf("%s-%s", prefix, randHex(6))
}
