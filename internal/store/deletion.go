package store

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
)

// ErrNotFound indicates a deletion target matched no events.
var ErrNotFound = errors.New("store: deletion target not found")

// ApplyDeletion resolves the target, removes the given (already
// policy-validated) field paths from matching events, persists the
// events and appends the deletion ledger record.
func (s *Store) ApplyDeletion(rec audit.DeletionRecord) (audit.DeletionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	targets := s.selectTargetLocked(rec.Target)
	if len(targets) == 0 {
		return rec, fmt.Errorf("%w: %s/%s", ErrNotFound, rec.Target.Type, rec.Target.ID)
	}

	fieldCounts := make(map[string]int)
	affected := 0
	for _, idx := range targets {
		ev := &s.events[idx]
		changed := false
		for _, path := range rec.RequestedFields {
			if removed := removeFieldPath(ev, path); removed > 0 {
				fieldCounts[path] += removed
				changed = true
			}
		}
		if changed {
			affected++
		}
	}

	rec.EventsAffected = affected
	rec.RemovedFields = make([]audit.RemovedField, 0, len(fieldCounts))
	for path, count := range fieldCounts {
		rec.RemovedFields = append(rec.RemovedFields, audit.RemovedField{Path: path, Occurrences: count})
	}
	sort.Slice(rec.RemovedFields, func(i, j int) bool {
		return rec.RemovedFields[i].Path < rec.RemovedFields[j].Path
	})
	rec.Status = "applied"
	s.deletions = append(s.deletions, rec)

	if err := s.persistEventsLocked(); err != nil {
		return rec, err
	}
	if err := atomicx.WriteJSON(s.DeletionsPath(), s.deletions); err != nil {
		return rec, err
	}
	return rec, nil
}

// RecordRejected persists a rejected deletion request without touching
// any event.
func (s *Store) RecordRejected(rec audit.DeletionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec.Status = "rejected"
	s.deletions = append(s.deletions, rec)
	return atomicx.WriteJSON(s.DeletionsPath(), s.deletions)
}

func (s *Store) selectTargetLocked(t audit.DeletionTarget) []int {
	idxs := make([]int, 0)
	for i, ev := range s.events {
		switch t.Type {
		case "event":
			if ev.EventID == t.ID {
				idxs = append(idxs, i)
			}
		case "chain":
			if ev.TraceID == t.ID {
				idxs = append(idxs, i)
			}
		case "subject":
			if ev.Actor.UserID == t.ID {
				idxs = append(idxs, i)
			}
		}
	}
	return idxs
}

// removeFieldPath deletes a dotted path from an event. It returns the
// number of leaf fields removed (0 or 1 per path per event).
func removeFieldPath(ev *audit.Event, path string) int {
	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return 0
	}
	switch parts[0] {
	case "actor":
		if len(parts) != 2 {
			return 0
		}
		switch parts[1] {
		case "email":
			if ev.Actor.Email != "" {
				ev.Actor.Email = ""
				return 1
			}
		case "phone":
			if ev.Actor.Phone != "" {
				ev.Actor.Phone = ""
				return 1
			}
		}
		return 0
	case "payload":
		return deleteMapPath(ev.Payload, parts[1:])
	default:
		return 0
	}
}

func deleteMapPath(m map[string]any, parts []string) int {
	if m == nil || len(parts) == 0 {
		return 0
	}
	key := parts[0]
	if len(parts) == 1 {
		if _, ok := m[key]; ok {
			delete(m, key)
			return 1
		}
		return 0
	}
	child, ok := m[key].(map[string]any)
	if !ok {
		return 0
	}
	return deleteMapPath(child, parts[1:])
}
