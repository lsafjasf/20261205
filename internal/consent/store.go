package consent

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"sync"
	"time"

	"consentflow/internal/catalog"
	"consentflow/internal/jsonfs"
)

// authFileName is the only file the consent store ever touches.
// Tutorial completion lives in a separate package and file by design:
// reading a tutorial must never create an authorization record.
const authFileName = "authorizations.json"

// Decision records one real user choice about one permission target.
type Decision struct {
	Granted   bool      `json:"granted"`
	Reason    string    `json:"reason,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Grant is the on-disk view of a decision, keyed by target id.
type Grant struct {
	TargetID  string    `json:"targetId"`
	Granted   bool      `json:"granted"`
	Reason    string    `json:"reason,omitempty"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
}

type fileFormat struct {
	// Version allows future on-disk migrations without ambiguity.
	Version int              `json:"version"`
	Grants  map[string]Grant `json:"grants"`
}

// Store persists real authorizations only.
type Store struct {
	mu     sync.RWMutex
	fs     *jsonfs.Store
	grants map[string]Grant
}

// OpenStore loads authorizations from dir, creating the directory and
// an empty record set when needed.
func OpenStore(dir string) (*Store, error) {
	fsStore, err := jsonfs.OpenStore(dir)
	if err != nil {
		return nil, err
	}
	store := &Store{fs: fsStore, grants: map[string]Grant{}}

	var onDisk fileFormat
	if err := fsStore.Load(authFileName, &onDisk); err != nil {
		fsStore.Close()
		return nil, err
	}
	if onDisk.Version != 0 && onDisk.Version != 1 {
		fsStore.Close()
		return nil, fmt.Errorf("consent: unsupported file version %d", onDisk.Version)
	}
	for id, grant := range onDisk.Grants {
		grant.TargetID = id
		store.grants[id] = grant
	}
	return store, nil
}

// Close releases the underlying os.Root handle.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fs.Close()
}

// Grant records explicit consent for a target and persists immediately.
func (s *Store) Grant(targetID, reason string, now time.Time) error {
	return s.write(targetID, true, reason, now)
}

// Revoke removes consent for a target and persists immediately. New
// requests observe the revocation without any process restart.
func (s *Store) Revoke(targetID, reason string, now time.Time) error {
	return s.write(targetID, false, reason, now)
}

func (s *Store) write(targetID string, granted bool, reason string, now time.Time) error {
	if targetID == "" {
		return fmt.Errorf("consent: target id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	s.grants[targetID] = Grant{
		TargetID:  targetID,
		Granted:   granted,
		Reason:    reason,
		UpdatedAt: now.UTC(),
	}
	return s.persistLocked()
}

// IsGranted answers from the current in-memory state on every call, so
// permission changes affect every subsequent request immediately.
func (s *Store) IsGranted(targetID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.grants[targetID].Granted
}

// Decision returns the latest recorded choice for a target. The second
// result is false when the user has never made a real decision.
func (s *Store) Decision(targetID string) (Decision, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	grant, ok := s.grants[targetID]
	if !ok {
		return Decision{}, false
	}
	return Decision{
		Granted:   grant.Granted,
		Reason:    grant.Reason,
		UpdatedAt: grant.UpdatedAt,
	}, true
}

// Grants iterates over all recorded decisions sorted by target id.
func (s *Store) Grants() iter.Seq[Grant] {
	s.mu.RLock()
	snapshot := maps.Clone(s.grants)
	s.mu.RUnlock()

	ids := slices.Sorted(maps.Keys(snapshot))
	return func(yield func(Grant) bool) {
		for _, id := range ids {
			if !yield(snapshot[id]) {
				return
			}
		}
	}
}

// SnapshotForFeature reports per-target decisions for one feature.
func (s *Store) SnapshotForFeature(c *catalog.Catalog, featureID string) (map[string]Decision, error) {
	targets, err := c.Targets(featureID)
	if err != nil {
		return nil, err
	}
	result := make(map[string]Decision, len(targets))
	for _, target := range targets {
		if decision, ok := s.Decision(target.ID); ok {
			result[target.ID] = decision
		}
	}
	return result, nil
}

// persistLocked must be called with the write lock held.
func (s *Store) persistLocked() error {
	onDisk := fileFormat{Version: 1, Grants: map[string]Grant{}}
	for id, grant := range s.grants {
		grant.TargetID = id
		onDisk.Grants[id] = grant
	}
	return s.fs.WriteAtomically(authFileName, onDisk)
}
