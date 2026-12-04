package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"crossdevicesync/internal/session"
)

var ErrNotFound = errors.New("store: not found")

// Store is an in-memory, mutex-protected repository that mirrors its state
// to two JSON files with atomic rename.
type Store struct {
	mu      sync.RWMutex
	dir     string
	data    *sessionsFile
	devices *devicesFile
}

// Open loads the JSON files under dir, creating them on first use.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("store: create dir: %w", err)
	}
	s := &Store{
		dir: dir,
		data: &sessionsFile{
			Sessions:  map[string]*session.Session{},
			Snapshots: map[string][]*Snapshot{},
			Conflicts: map[string][]*session.Conflict{},
		},
		devices: &devicesFile{Devices: map[string]*DeviceState{}},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	if err := readJSON(filepath.Join(s.dir, "sessions.json"), s.data); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, "devices.json"), s.devices); err != nil {
		return err
	}
	// Make sure both JSON files exist on disk from the very first run, even
	// before any session or device operation has been recorded.
	if err := s.persistSessions(); err != nil {
		return err
	}
	if err := s.persistDevices(); err != nil {
		return err
	}
	return nil
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: read %s: %w", path, err)
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("store: parse %s: %w", path, err)
	}
	return nil
}

// persistSessions writes the session file. Callers must hold the lock.
func (s *Store) persistSessions() error {
	return writeJSONAtomic(filepath.Join(s.dir, "sessions.json"), s.data)
}

// persistDevices writes the device file. Callers must hold the lock.
func (s *Store) persistDevices() error {
	return writeJSONAtomic(filepath.Join(s.dir, "devices.json"), s.devices)
}

func writeJSONAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("store: marshal %s: %w", path, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("store: write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("store: rename %s: %w", tmp, err)
	}
	return nil
}

// CreateSession stores a brand-new session and its first revision snapshot.
func (s *Store) CreateSession(sess *session.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Sessions[sess.ID]; ok {
		return fmt.Errorf("store: session %s already exists", sess.ID)
	}
	sess.Revision = 1
	copy := *sess
	s.data.Sessions[sess.ID] = &copy
	s.data.Snapshots[sess.ID] = []*Snapshot{{Revision: 1, Session: &copy}}
	return s.persistSessions()
}

// GetSession returns a deep copy so callers cannot mutate stored state.
func (s *Store) GetSession(id string) (*session.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.data.Sessions[id]
	if !ok {
		return nil, fmt.Errorf("%w: session %s", ErrNotFound, id)
	}
	return clone(sess), nil
}

// SnapshotAt returns the session as the device last knew it at baseRevision.
func (s *Store) SnapshotAt(id string, baseRevision int64) (*session.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, snap := range s.data.Snapshots[id] {
		if snap.Revision == baseRevision {
			return clone(snap.Session), nil
		}
	}
	if baseRevision == 0 {
		return &session.Session{ID: id}, nil
	}
	return nil, fmt.Errorf("%w: base revision %d of session %s expired or unknown", ErrNotFound, baseRevision, id)
}

// ApplyMerge stores the merged session, prunes old snapshots and upserts
// conflicts (identical conflict ids never duplicate).
func (s *Store) ApplyMerge(merged *session.Session, conflicts []session.Conflict) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.data.Sessions[merged.ID]
	if current == nil {
		return fmt.Errorf("%w: session %s", ErrNotFound, merged.ID)
	}
	merged.Revision = current.Revision + 1
	copy := clone(merged)
	s.data.Sessions[merged.ID] = copy
	snaps := append(s.data.Snapshots[merged.ID], &Snapshot{Revision: merged.Revision, Session: copy})
	if len(snaps) > maxSnapshotsPerSession {
		snaps = snaps[len(snaps)-maxSnapshotsPerSession:]
	}
	s.data.Snapshots[merged.ID] = snaps

	existing := map[string]bool{}
	for _, c := range s.data.Conflicts[merged.ID] {
		existing[c.ID] = true
	}
	for i := range conflicts {
		if existing[conflicts[i].ID] {
			continue
		}
		c := conflicts[i]
		s.data.Conflicts[merged.ID] = append(s.data.Conflicts[merged.ID], &c)
		existing[c.ID] = true
	}
	sort.Slice(s.data.Conflicts[merged.ID], func(i, j int) bool {
		return s.data.Conflicts[merged.ID][i].CreatedAt.Before(s.data.Conflicts[merged.ID][j].CreatedAt)
	})
	return s.persistSessions()
}

// ListConflicts returns the conflict page data for one session.
func (s *Store) ListConflicts(sessionID string) ([]session.Conflict, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.data.Sessions[sessionID]; !ok {
		return nil, fmt.Errorf("%w: session %s", ErrNotFound, sessionID)
	}
	out := make([]session.Conflict, 0, len(s.data.Conflicts[sessionID]))
	for _, c := range s.data.Conflicts[sessionID] {
		out = append(out, *c)
	}
	return out, nil
}

// ResolveConflict marks a conflict as decided and applies the picked value.
func (s *Store) ResolveConflict(sessionID, conflictID string, resolution session.Resolution) (*session.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var target *session.Conflict
	for _, c := range s.data.Conflicts[sessionID] {
		if c.ID == conflictID {
			target = c
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("%w: conflict %s", ErrNotFound, conflictID)
	}
	sess := s.data.Sessions[sessionID]
	if sess == nil {
		return nil, fmt.Errorf("%w: session %s", ErrNotFound, sessionID)
	}
	applyResolution(sess, target, resolution)
	now := time.Now().UTC()
	target.Resolution = resolution
	target.ResolvedAt = &now
	sess.Revision++
	sess.UpdatedAt = now
	s.data.Snapshots[sessionID] = append(s.data.Snapshots[sessionID], &Snapshot{Revision: sess.Revision, Session: clone(sess)})
	if err := s.persistSessions(); err != nil {
		return nil, err
	}
	return clone(sess), nil
}
