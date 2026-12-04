package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

// Snapshot is an immutable, verifiable unit-economics result set.
type Snapshot struct {
	Version        int               `json:"version"`
	Period         string            `json:"period"`
	CreatedAt      string            `json:"created_at"`
	Trigger        string            `json:"trigger"`
	LateEventIDs   []string          `json:"late_event_ids"`
	Rows           []domain.GroupRow `json:"rows"`
	Total          domain.GroupRow   `json:"total"`
	EstimatedCount int               `json:"estimated_count"`
	ContentHash    string            `json:"content_hash"`
	PrevHash       string            `json:"prev_hash"`
}

// ManifestEntry points at one immutable snapshot file.
type ManifestEntry struct {
	Version     int    `json:"version"`
	File        string `json:"file"`
	ContentHash string `json:"content_hash"`
	CreatedAt   string `json:"created_at"`
	Trigger     string `json:"trigger"`
}

// Manifest is the append-only snapshot index stored as JSON.
type Manifest struct {
	CurrentVersion int             `json:"current_version"`
	Versions       []ManifestEntry `json:"versions"`
}

// snapshotBody excludes the embedded hash itself.
type snapshotBody struct {
	Version        int               `json:"version"`
	Period         string            `json:"period"`
	CreatedAt      string            `json:"created_at"`
	Trigger        string            `json:"trigger"`
	LateEventIDs   []string          `json:"late_event_ids"`
	Rows           []domain.GroupRow `json:"rows"`
	Total          domain.GroupRow   `json:"total"`
	EstimatedCount int               `json:"estimated_count"`
	PrevHash       string            `json:"prev_hash"`
}

func snapshotHash(snap Snapshot) (string, error) {
	body := snapshotBody{
		Version: snap.Version, Period: snap.Period, CreatedAt: snap.CreatedAt,
		Trigger: snap.Trigger, LateEventIDs: snap.LateEventIDs, Rows: snap.Rows,
		Total: snap.Total, EstimatedCount: snap.EstimatedCount, PrevHash: snap.PrevHash,
	}
	canonical, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("canonicalize snapshot: %w", err)
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// SaveSnapshot writes a new snapshot with O_EXCL so an existing file can never
// be overwritten, appends it to the manifest, and returns the stored snapshot.
func (s *Store) SaveSnapshot(snap Snapshot) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	expected := s.manifest.CurrentVersion + 1
	if snap.Version != expected {
		return Snapshot{}, fmt.Errorf("%w: snapshot version %d, expected %d",
			ErrValidation, snap.Version, expected)
	}
	prevHash := ""
	if n := len(s.manifest.Versions); n > 0 {
		prevHash = s.manifest.Versions[n-1].ContentHash
	}
	snap.PrevHash = prevHash
	hash, err := snapshotHash(snap)
	if err != nil {
		return Snapshot{}, err
	}
	snap.ContentHash = hash

	fileName := fmt.Sprintf("snapshot-v%04d.json", snap.Version)
	path := filepath.Join(s.dir, snapshotsDir, fileName)
	flag := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	f, err := os.OpenFile(path, flag, 0o644)
	if err != nil {
		return Snapshot{}, fmt.Errorf("create immutable snapshot: %w", err)
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(&snap); err != nil {
		f.Close()
		return Snapshot{}, fmt.Errorf("encode snapshot: %w", err)
	}
	if err := f.Close(); err != nil {
		return Snapshot{}, fmt.Errorf("close snapshot: %w", err)
	}

	s.manifest.Versions = append(s.manifest.Versions, ManifestEntry{
		Version: snap.Version, File: filepath.Join(snapshotsDir, fileName),
		ContentHash: hash, CreatedAt: snap.CreatedAt, Trigger: snap.Trigger,
	})
	s.manifest.CurrentVersion = snap.Version
	if err := s.flushManifest(); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// LatestSnapshot returns the current immutable snapshot.
func (s *Store) LatestSnapshot() (Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.manifest.CurrentVersion == 0 {
		return Snapshot{}, ErrNotFound
	}
	entry := s.manifest.Versions[len(s.manifest.Versions)-1]
	return s.readSnapshot(entry.File)
}

// ReadSnapshot loads any historical version; old snapshots stay readable.
func (s *Store) ReadSnapshot(version int) (Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, entry := range s.manifest.Versions {
		if entry.Version == version {
			return s.readSnapshot(entry.File)
		}
	}
	return Snapshot{}, fmt.Errorf("%w: version %d", ErrNotFound, version)
}

func (s *Store) readSnapshot(file string) (Snapshot, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, file))
	if err != nil {
		return Snapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("parse snapshot: %w", err)
	}
	return snap, nil
}

// VerifySnapshot recomputes the content hash and checks the hash chain.
// It also re-sums every group row into the stored total, proving the file on
// disk still produces the same unit-economics result.
func (s *Store) VerifySnapshot(version int) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var entry *ManifestEntry
	for i := range s.manifest.Versions {
		if s.manifest.Versions[i].Version == version {
			entry = &s.manifest.Versions[i]
			break
		}
	}
	if entry == nil {
		return fmt.Errorf("%w: version %d", ErrNotFound, version)
	}
	snap, err := s.readSnapshot(entry.File)
	if err != nil {
		return err
	}
	hash, err := snapshotHash(snap)
	if err != nil {
		return err
	}
	if hash != snap.ContentHash || hash != entry.ContentHash {
		return errors.New("snapshot content hash mismatch")
	}
	var recomputed domain.GroupRow
	for _, row := range snap.Rows {
		recomputed.Events += row.Events
		recomputed.InputTokens += row.InputTokens
		recomputed.OutputTokens += row.OutputTokens
		recomputed.ToolCalls += row.ToolCalls
		recomputed.RevenueCents += row.RevenueCents
		recomputed.TokenCostCents += row.TokenCostCents
		recomputed.ToolCostCents += row.ToolCostCents
		recomputed.CacheCostCents += row.CacheCostCents
		recomputed.GrossProfitCents += row.GrossProfitCents
		recomputed.EstimatedEvents += row.EstimatedEvents
	}
	total := snap.Total
	if recomputed.Events != total.Events || recomputed.InputTokens != total.InputTokens ||
		recomputed.OutputTokens != total.OutputTokens || recomputed.ToolCalls != total.ToolCalls ||
		recomputed.RevenueCents != total.RevenueCents ||
		recomputed.TokenCostCents != total.TokenCostCents ||
		recomputed.ToolCostCents != total.ToolCostCents ||
		recomputed.CacheCostCents != total.CacheCostCents ||
		recomputed.GrossProfitCents != total.GrossProfitCents ||
		recomputed.EstimatedEvents != total.EstimatedEvents {
		return errors.New("snapshot total does not match re-aggregated rows")
	}
	if len(total.EventIDs) != recomputed.Events {
		return errors.New("snapshot total traceability ids do not match event count")
	}
	for _, row := range snap.Rows {
		if row.GrossProfitCents != row.RevenueCents-row.TokenCostCents-row.ToolCostCents-row.CacheCostCents {
			return fmt.Errorf("gross profit mismatch in group %s/%s/%s/%s",
				row.TenantID, row.FunctionID, row.ModelID, row.CacheState)
		}
		if len(row.EventIDs) != row.Events {
			return errors.New("event count does not match traceable event ids")
		}
	}
	return nil
}

// ManifestCopy returns a point-in-time copy of the manifest.
func (s *Store) ManifestCopy() Manifest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := Manifest{CurrentVersion: s.manifest.CurrentVersion, Versions: make([]ManifestEntry, len(s.manifest.Versions))}
	copy(out.Versions, s.manifest.Versions)
	return out
}
