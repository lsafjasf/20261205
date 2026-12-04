package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Store is a file-backed, std-library-only persistence layer.
type Store struct {
	root string
	mu   sync.Mutex
}

const (
	configFile  = "config_version.json"
	snapshotDir = "snapshots"
	reportDir   = "reports"
	repairDir   = "repairs"
)

// New opens (and lazily initializes) a store under root.
func New(root string) (*Store, error) {
	for _, sub := range []string{snapshotDir, reportDir, repairDir} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", sub, err)
		}
	}
	s := &Store{root: root}
	if _, err := os.Stat(s.configPath()); errors.Is(err, os.ErrNotExist) {
		initial := ConfigVersion{
			Version:        1,
			PromptVersion:  "v3",
			TemplateDigest: "sha256:9f2d7c1a4b0e",
			ToolKeys: map[string]string{
				"openai": "sk-proj-9f8e7d6c5b4a39281706f5e4d3c2b1a0",
				"github": "ghp_exampleToken0123456789abcdefghijklmno",
			},
			UpdatedAt: nowUTC(),
			Note:      "initial protected configuration (contains secrets, kept local only)",
		}
		if err := s.writeJSON(s.configPath(), initial); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) configPath() string { return filepath.Join(s.root, configFile) }

// CurrentConfig returns the active config version.
func (s *Store) CurrentConfig() (ConfigVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readConfigLocked()
}

func (s *Store) readConfigLocked() (ConfigVersion, error) {
	data, err := os.ReadFile(s.configPath())
	if err != nil {
		return ConfigVersion{}, err
	}
	var config ConfigVersion
	if err := json.Unmarshal(data, &config); err != nil {
		return ConfigVersion{}, err
	}
	return config, nil
}

// SaveSnapshot persists a JSON snapshot of the old config and old trigger
// input before a fix, and returns the absolute snapshot file path.
func (s *Store) SaveSnapshot(snapshot Snapshot) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot.CreatedAt = nowUTC()
	file := filepath.Join(s.root, snapshotDir, snapshot.ID+".json")
	snapshot.SnapshotFile = file
	if err := s.writeJSON(file, snapshot); err != nil {
		return "", err
	}
	return file, nil
}

// ListSnapshots returns all snapshots ordered by creation time (newest last).
func (s *Store) ListSnapshots() ([]Snapshot, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, snapshotDir))
	if err != nil {
		return nil, err
	}
	snapshots := make([]Snapshot, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var snapshot Snapshot
		path := filepath.Join(s.root, snapshotDir, entry.Name())
		if err := readJSON(path, &snapshot); err != nil {
			continue
		}
		snapshots = append(snapshots, snapshot)
	}
	sort.Slice(snapshots, func(i, j int) bool { return snapshots[i].CreatedAt < snapshots[j].CreatedAt })
	return snapshots, nil
}

// AdvanceConfig stores the new config version after remediation.
func (s *Store) AdvanceConfig(next ConfigVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next.UpdatedAt = nowUTC()
	return s.writeJSON(s.configPath(), next)
}

// SaveReport writes a detector report as JSON and returns its path.
func (s *Store) SaveReport(id string, payload any) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.root, reportDir, id+".json")
	return path, s.writeJSON(path, payload)
}

// ListReports returns stored report file names.
func (s *Store) ListReports() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, reportDir))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// ReadReport returns the raw JSON of a stored detector report.
func (s *Store) ReadReport(id string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.ReadFile(filepath.Join(s.root, reportDir, id+".json"))
}

// SaveRepair writes a remediation record as JSON and returns its path.
func (s *Store) SaveRepair(id string, payload any) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.root, repairDir, id+".json")
	return path, s.writeJSON(path, payload)
}

func (s *Store) writeJSON(path string, payload any) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
