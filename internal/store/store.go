package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"retirementcalendar/internal/domain"
)

type Store struct {
	dir string
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) StatePath() string {
	return filepath.Join(s.dir, "state.json")
}

func (s *Store) snapshotDir() string {
	return filepath.Join(s.dir, "snapshots")
}

func (s *Store) LoadState() (domain.State, error) {
	var state domain.State
	data, err := os.ReadFile(s.StatePath())
	if errors.Is(err, os.ErrNotExist) {
		state.Models = []domain.Model{}
		state.Dependencies = []domain.Dependency{}
		state.Batches = []domain.Batch{}
		state.SnapshotIndex = []domain.SnapshotRef{}
		return state, nil
	}
	if err != nil {
		return state, fmt.Errorf("read state: %w", err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, fmt.Errorf("decode state: %w", err)
	}
	if state.Models == nil {
		state.Models = []domain.Model{}
	}
	if state.Dependencies == nil {
		state.Dependencies = []domain.Dependency{}
	}
	if state.Batches == nil {
		state.Batches = []domain.Batch{}
	}
	if state.SnapshotIndex == nil {
		state.SnapshotIndex = []domain.SnapshotRef{}
	}
	return state, nil
}

func (s *Store) SaveState(state domain.State) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	return atomicWrite(s.StatePath(), data)
}

func (s *Store) WriteSnapshot(kind, subject string, before, after any, metadata map[string]string) (domain.SnapshotRef, error) {
	if err := os.MkdirAll(s.snapshotDir(), 0o755); err != nil {
		return domain.SnapshotRef{}, fmt.Errorf("create snapshot directory: %w", err)
	}
	id := newID("snap")
	now := time.Now().UTC()
	name := fmt.Sprintf("%s-%s-%s.json", now.Format("20060102T150405.000000000Z"), kind, id)
	payload := struct {
		ID        string            `json:"id"`
		Kind      string            `json:"kind"`
		Subject   string            `json:"subject"`
		CreatedAt time.Time         `json:"created_at"`
		Before    any               `json:"before"`
		After     any               `json:"after"`
		Metadata  map[string]string `json:"metadata,omitempty"`
	}{
		ID:        id,
		Kind:      kind,
		Subject:   subject,
		CreatedAt: now,
		Before:    before,
		After:     after,
		Metadata:  metadata,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return domain.SnapshotRef{}, fmt.Errorf("encode snapshot: %w", err)
	}
	data = append(data, '\n')
	file := filepath.ToSlash(filepath.Join("snapshots", name))
	if err := atomicWrite(filepath.Join(s.dir, filepath.FromSlash(file)), data); err != nil {
		return domain.SnapshotRef{}, err
	}
	return domain.SnapshotRef{
		ID:        id,
		Kind:      kind,
		Subject:   subject,
		File:      file,
		CreatedAt: now,
	}, nil
}

func (s *Store) ReadSnapshot(file string) ([]byte, error) {
	clean := filepath.Clean(filepath.FromSlash(file))
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return nil, fmt.Errorf("invalid snapshot path")
	}
	snapshotRoot := filepath.Clean(filepath.Join(s.dir, "snapshots"))
	full := filepath.Clean(filepath.Join(s.dir, clean))
	rel, err := filepath.Rel(snapshotRoot, full)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return nil, fmt.Errorf("snapshot path is outside snapshot directory")
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, fmt.Errorf("read snapshot: %w", err)
	}
	return data, nil
}

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create parent directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".write-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary file: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temporary file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace file: %w", err)
	}
	return nil
}

func newID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b)
}
