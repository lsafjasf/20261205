package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

var (
	ErrNotFound      = errors.New("record not found")
	ErrAlreadyExists = errors.New("record already exists")
	ErrValidation    = errors.New("validation failed")
)

const (
	eventsFile   = "events.json"
	costsFile    = "costs.json"
	vouchersFile = "vouchers.json"
	manifestFile = "manifest.json"
	snapshotsDir = "snapshots"
)

// Store is the JSON-backed, mutex-protected service state. Every mutation
// flushes the affected ledger file before returning, so results are backed by
// on-disk JSON that can be inspected and re-verified.
type Store struct {
	mu       sync.RWMutex
	dir      string
	events   map[string]domain.UsageEvent
	costs    map[string]domain.CostRecord
	vouchers map[string]domain.Voucher
	manifest Manifest
}

// Open loads (or initializes) a store rooted at dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, snapshotsDir), 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		dir:      dir,
		events:   map[string]domain.UsageEvent{},
		costs:    map[string]domain.CostRecord{},
		vouchers: map[string]domain.Voucher{},
	}
	if err := loadJSON(filepath.Join(dir, eventsFile), &s.events); err != nil {
		return nil, err
	}
	if err := loadJSON(filepath.Join(dir, costsFile), &s.costs); err != nil {
		return nil, err
	}
	if err := loadJSON(filepath.Join(dir, vouchersFile), &s.vouchers); err != nil {
		return nil, err
	}
	if err := loadJSON(filepath.Join(dir, manifestFile), &s.manifest); err != nil {
		return nil, err
	}
	if s.manifest.Versions == nil {
		s.manifest = Manifest{CurrentVersion: 0, Versions: []ManifestEntry{}}
	}
	return s, nil
}

func loadJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// writeJSON serializes via a temp file and atomically renames into place.
func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename %s: %w", tmp, err)
	}
	return nil
}

func (s *Store) flushEvents() error {
	return writeJSON(filepath.Join(s.dir, eventsFile), s.events)
}

func (s *Store) flushCosts() error {
	return writeJSON(filepath.Join(s.dir, costsFile), s.costs)
}

func (s *Store) flushVouchers() error {
	return writeJSON(filepath.Join(s.dir, vouchersFile), s.vouchers)
}

func (s *Store) flushManifest() error {
	return writeJSON(filepath.Join(s.dir, manifestFile), &s.manifest)
}

// Dir returns the on-disk root of the JSON store.
func (s *Store) Dir() string { return s.dir }
