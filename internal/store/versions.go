package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"promptmatrix/internal/matrix"
)

// Snapshot wraps a matrix version with bookkeeping metadata.
type Snapshot struct {
	Version int            `json:"version"`
	Hash    string         `json:"hash"`
	Reason  string         `json:"reason"`
	Matrix  *matrix.Matrix `json:"matrix"`
}

func (s *Store) versionPath(version int) string {
	return filepath.Join(s.Dir, versionsDir, fmt.Sprintf("v%d.json", version))
}

// SaveVersion writes a numbered, immutable snapshot of the matrix.
// The caller must hold the store lock.
func (s *Store) SaveVersion(version int, reason string, m *matrix.Matrix) (*Snapshot, error) {
	snap := &Snapshot{
		Version: version,
		Hash:    matrix.DocumentHash(m),
		Reason:  reason,
		Matrix:  m,
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := atomicWrite(s.versionPath(version), data); err != nil {
		return nil, err
	}
	return snap, nil
}

// ListVersions returns snapshots newest first without their matrix payload.
func (s *Store) ListVersions() ([]Snapshot, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, versionsDir))
	if err != nil {
		return nil, err
	}
	out := []Snapshot{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Dir, versionsDir, e.Name()))
		if err != nil {
			return nil, err
		}
		var snap Snapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			return nil, err
		}
		snap.Matrix = nil
		out = append(out, snap)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version > out[j].Version })
	return out, nil
}

// LoadVersion reads one full snapshot.
func (s *Store) LoadVersion(version int) (*Snapshot, error) {
	data, err := os.ReadFile(s.versionPath(version))
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("version %d not found", version)
	}
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// LatestVersion returns the highest stored version, or 0 when none exists.
func (s *Store) LatestVersion() (int, error) {
	versions, err := s.ListVersions()
	if err != nil {
		return 0, err
	}
	if len(versions) == 0 {
		return 0, nil
	}
	return versions[0].Version, nil
}
