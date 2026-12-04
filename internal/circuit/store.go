// Package circuit implements the consecutive-failure circuit breaker,
// degradation/pause decisions, the recovery stable window and the persisted
// manual override (with an explicit expiry time) stored as JSON.
package circuit

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// OverrideMode is the enforced manual mode.
const (
	OverrideHealthy = "healthy" // 强制恢复正常（绕过自动熔断）
	OverrideDegrade = "degrade" // 强制降级：本地 Mock 兜底
	OverridePause   = "pause"   // 强制暂停：快速拒绝新请求
)

// Override is the JSON document persisted to override.json.
type Override struct {
	Mode          string    `json:"mode"`
	Reason        string    `json:"reason"`
	Operator      string    `json:"operator"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	ExpiresAtUnix int64     `json:"expires_at_unix"`
	TTLSeconds    int       `json:"ttl_seconds"`
}

// Active reports whether the override is still within its expiry window.
func (o *Override) Active(now time.Time) bool {
	return o != nil && now.Before(o.ExpiresAt)
}

// Store persists one Override document at a fixed JSON path.
type Store struct {
	path string
}

// NewStore creates a store backed by path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Path returns the JSON file path.
func (s *Store) Path() string { return s.path }

// Save writes the override as indented JSON (atomically via temp+rename).
func (s *Store) Save(o *Override) error {
	if o == nil {
		return errors.New("override is nil")
	}
	if dir := filepath.Dir(s.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".override-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

// Load reads the override; a missing file yields (nil, nil).
func (s *Store) Load() (*Override, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var o Override
	if err := json.Unmarshal(data, &o); err != nil {
		return nil, err
	}
	return &o, nil
}

// Clear removes the override file; absence is not an error.
func (s *Store) Clear() error {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// FileExists reports whether the JSON file currently exists.
func (s *Store) FileExists() bool {
	_, err := os.Stat(s.path)
	return err == nil
}
