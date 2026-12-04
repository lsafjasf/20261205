package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func (s *Store) writeReviewsLocked() error {
	s.reviews.SchemaVersion = 1
	s.reviews.UpdatedAt = s.now().UTC()
	return writeJSON(s.paths.Reviews, s.reviews)
}

func (s *Store) writeInvalidationsLocked() error {
	s.invalidations.SchemaVersion = 1
	s.invalidations.UpdatedAt = s.now().UTC()
	return writeJSON(s.paths.Invalidations, s.invalidations)
}

func (s *Store) writeRuntimeLocked() error {
	s.runtime.SchemaVersion = 1
	s.runtime.UpdatedAt = s.now().UTC()
	return writeJSON(s.paths.Runtime, s.runtime)
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("编码 JSON: %w", err)
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), ".json-*")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return fmt.Errorf("设置文件权限: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("写入临时文件: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("同步临时文件: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("替换 JSON 文件: %w", err)
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

type FileHealth struct {
	Key        string     `json:"key"`
	Path       string     `json:"path"`
	Exists     bool       `json:"exists"`
	ValidJSON  bool       `json:"validJson"`
	Bytes      int64      `json:"bytes"`
	ModifiedAt *time.Time `json:"modifiedAt,omitempty"`
	Error      string     `json:"error,omitempty"`
}

type Health struct {
	Dir                 string       `json:"dir"`
	Files               []FileHealth `json:"files"`
	ReviewRecords       int          `json:"reviewRecords"`
	InvalidationRecords int          `json:"invalidationRecords"`
}

func (s *Store) Health() Health {
	s.mu.Lock()
	paths := s.paths
	reviewCount := len(s.reviews.Records)
	invalidationCount := len(s.invalidations.Records)
	s.mu.Unlock()

	files := []FileHealth{
		checkFile("reviews", paths.Reviews),
		checkFile("invalidations", paths.Invalidations),
		checkFile("runtime", paths.Runtime),
	}
	return Health{
		Dir:                 s.dir,
		Files:               files,
		ReviewRecords:       reviewCount,
		InvalidationRecords: invalidationCount,
	}
}

func checkFile(key, path string) FileHealth {
	status := FileHealth{Key: key, Path: path}
	info, err := os.Stat(path)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.Exists = true
	status.Bytes = info.Size()
	modified := info.ModTime().UTC()
	status.ModifiedAt = &modified
	data, err := os.ReadFile(path)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.ValidJSON = json.Valid(bytes.TrimSpace(data))
	if !status.ValidJSON {
		status.Error = "文件内容不是有效 JSON"
	}
	return status
}
