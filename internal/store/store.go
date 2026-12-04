// Package store is the persistent event log for the audit service.
// Events live in memory behind a RWMutex and are atomically persisted
// to events.json; the deletion ledger is persisted to deletions.json.
package store

import (
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
)

// Store holds all audit events and deletion records for one data dir.
type Store struct {
	mu        sync.RWMutex
	dir       string
	events    []audit.Event
	deletions []audit.DeletionRecord
}

// Open loads (or initialises) the store under dataDir.
func Open(dataDir string) (*Store, error) {
	s := &Store{dir: dataDir}
	eventsPath := filepath.Join(dataDir, "events.json")
	if atomicx.FileExists(eventsPath) {
		var events []audit.Event
		if err := atomicx.ReadJSON(eventsPath, &events); err != nil {
			return nil, fmt.Errorf("load events: %w", err)
		}
		s.events = events
	}
	deletionsPath := filepath.Join(dataDir, "deletions.json")
	if atomicx.FileExists(deletionsPath) {
		var records []audit.DeletionRecord
		if err := atomicx.ReadJSON(deletionsPath, &records); err != nil {
			return nil, fmt.Errorf("load deletions: %w", err)
		}
		s.deletions = records
	}
	return s, nil
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// EventsPath returns the events.json path.
func (s *Store) EventsPath() string { return filepath.Join(s.dir, "events.json") }

// DeletionsPath returns the deletions.json path.
func (s *Store) DeletionsPath() string { return filepath.Join(s.dir, "deletions.json") }

// Append assigns the next monotonic seq (and a timestamp when missing),
// stores the event and persists the full log.
func (s *Store) Append(ev audit.Event) (audit.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev.Seq = s.nextSeqLocked() + 1
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	} else {
		ev.Timestamp = ev.Timestamp.UTC()
	}
	s.events = append(s.events, ev)
	if err := s.persistEventsLocked(); err != nil {
		return audit.Event{}, err
	}
	return ev, nil
}

// Seed replaces the log with the given events and assigns seqs in
// order. It is used by the local mock bootstrap and the demo.
func (s *Store) Seed(events []audit.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = make([]audit.Event, 0, len(events))
	for i, ev := range events {
		ev.Seq = int64(i + 1)
		if ev.Timestamp.IsZero() {
			ev.Timestamp = time.Now().UTC()
		}
		s.events = append(s.events, ev)
	}
	return s.persistEventsLocked()
}

// List returns a defensive copy of all events in seq order.
func (s *Store) List() []audit.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]audit.Event, len(s.events))
	copy(out, s.events)
	return out
}

// Get returns the event with the given event id.
func (s *Store) Get(eventID string) (audit.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, ev := range s.events {
		if ev.EventID == eventID {
			return ev, true
		}
	}
	return audit.Event{}, false
}

// Watermark snapshots the current sequence high-water mark.
func (s *Store) Watermark() audit.Watermark {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.watermarkLocked()
}

func (s *Store) watermarkLocked() audit.Watermark {
	wm := audit.Watermark{EventCount: len(s.events)}
	for _, ev := range s.events {
		if ev.Seq > wm.ThroughSeq {
			wm.ThroughSeq = ev.Seq
			wm.ThroughTS = ev.Timestamp
		}
		if ev.Timestamp.After(wm.ThroughTS) {
			wm.ThroughTS = ev.Timestamp
		}
	}
	return wm
}

// EventsRange returns events with afterSeq < seq <= throughSeq. If
// throughSeq is zero it defaults to the current high-water seq.
func (s *Store) EventsRange(afterSeq, throughSeq int64) []audit.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if throughSeq == 0 {
		throughSeq = s.nextSeqLocked()
	}
	out := make([]audit.Event, 0)
	for _, ev := range s.events {
		if ev.Seq > afterSeq && ev.Seq <= throughSeq {
			out = append(out, ev)
		}
	}
	return out
}

// Filter returns events matching the optional trace/kind filters.
func (s *Store) Filter(traceID string, kind audit.Kind, limit int) []audit.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]audit.Event, 0)
	for _, ev := range s.events {
		if traceID != "" && ev.TraceID != traceID {
			continue
		}
		if kind != "" && ev.Kind != kind {
			continue
		}
		out = append(out, ev)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// Deletions returns the deletion ledger in append order.
func (s *Store) Deletions() []audit.DeletionRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]audit.DeletionRecord, len(s.deletions))
	copy(out, s.deletions)
	return out
}

// AppendDeletion persists a deletion ledger record.
func (s *Store) AppendDeletion(rec audit.DeletionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletions = append(s.deletions, rec)
	return atomicx.WriteJSON(s.DeletionsPath(), s.deletions)
}

func (s *Store) nextSeqLocked() int64 {
	var max int64
	for _, ev := range s.events {
		if ev.Seq > max {
			max = ev.Seq
		}
	}
	return max
}

func (s *Store) persistEventsLocked() error {
	return atomicx.WriteJSON(s.EventsPath(), s.events)
}
