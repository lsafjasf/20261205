// Package store persists the citation domain model as plain JSON files. Every
// mutating operation is flushed to disk atomically, so stale markers and
// copied source identifiers always stay in sync with the JSON files.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("record not found")

// Store is a file-backed, goroutine-safe JSON store.
type Store struct {
	dir string
	mu  sync.RWMutex

	sources     map[string]Source
	evidence    map[string]Evidence
	documents   map[string]Document
	attachments map[string]Attachment
	events      []Event
}

// Open loads (or initializes) a store rooted at dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "attachments"), 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:         dir,
		sources:     map[string]Source{},
		evidence:    map[string]Evidence{},
		documents:   map[string]Document{},
		attachments: map[string]Attachment{},
	}
	if err := readJSON(filepath.Join(dir, "sources.json"), &s.sources); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "evidence.json"), &s.evidence); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "documents.json"), &s.documents); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "attachments.json"), &s.attachments); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "events.json"), &s.events); err != nil {
		return nil, err
	}
	return s, nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Dir returns the root data directory.
func (s *Store) Dir() string { return s.dir }

func (s *Store) flushLocked() error {
	if err := writeJSON(filepath.Join(s.dir, "sources.json"), s.sources); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, "evidence.json"), s.evidence); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, "documents.json"), s.documents); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, "attachments.json"), s.attachments); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.dir, "events.json"), s.events)
}

func (s *Store) recordEvent(kind string, payload map[string]any) {
	s.events = append(s.events, Event{At: nowUTC(), Kind: kind, Payload: payload})
}

// ---- sources ----

func (s *Store) PutSource(src Source) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sources[src.ID] = src
	s.recordEvent("source.put", map[string]any{"source_id": src.ID, "version": src.Version})
	return s.flushLocked()
}

func (s *Store) GetSource(id string) (Source, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	src, ok := s.sources[id]
	if !ok {
		return Source{}, fmt.Errorf("%w: source %q", ErrNotFound, id)
	}
	return src, nil
}

func (s *Store) ListSources() []Source {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Source, 0, len(s.sources))
	for _, src := range s.sources {
		out = append(out, src)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ---- evidence ----

func (s *Store) PutEvidence(ev Evidence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evidence[ev.ID] = ev
	s.recordEvent("evidence.put", map[string]any{"evidence_id": ev.ID, "source_id": ev.SourceID})
	return s.flushLocked()
}

func (s *Store) GetEvidence(id string) (Evidence, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ev, ok := s.evidence[id]
	if !ok {
		return Evidence{}, fmt.Errorf("%w: evidence %q", ErrNotFound, id)
	}
	return ev, nil
}

// ListEvidence returns all evidence records ordered by id.
func (s *Store) ListEvidence() []Evidence {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Evidence, 0, len(s.evidence))
	for _, ev := range s.evidence {
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// MarkEvidenceSuperseded links an immutable evidence record to its successor.
func (s *Store) MarkEvidenceSuperseded(oldID, newID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev, ok := s.evidence[oldID]
	if !ok {
		return fmt.Errorf("%w: evidence %q", ErrNotFound, oldID)
	}
	ev.SupersededBy = newID
	s.evidence[oldID] = ev
	return s.flushLocked()
}

// ---- documents ----

func (s *Store) PutDocument(doc Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.documents[doc.ID] = doc
	s.recordEvent("document.put", map[string]any{"document_id": doc.ID})
	return s.flushLocked()
}

func (s *Store) GetDocument(id string) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	doc, ok := s.documents[id]
	if !ok {
		return Document{}, fmt.Errorf("%w: document %q", ErrNotFound, id)
	}
	return doc, nil
}

// ListDocuments returns all documents ordered by id.
func (s *Store) ListDocuments() []Document {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Document, 0, len(s.documents))
	for _, doc := range s.documents {
		out = append(out, doc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// UpdateSentence replaces one sentence inside a document and persists it.
func (s *Store) UpdateSentence(docID string, sentence Sentence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.documents[docID]
	if !ok {
		return fmt.Errorf("%w: document %q", ErrNotFound, docID)
	}
	for i, sen := range doc.Sentences {
		if sen.ID == sentence.ID {
			doc.Sentences[i] = sentence
			doc.UpdatedAt = nowUTC()
			s.documents[docID] = doc
			s.recordEvent("sentence.update", map[string]any{
				"document_id": docID, "sentence_id": sentence.ID,
			})
			return s.flushLocked()
		}
	}
	return fmt.Errorf("%w: sentence %q", ErrNotFound, sentence.ID)
}

// MarkCitationsStale flags every citation pinning evidence of the given source.
// It returns the affected document/sentence pairs for downstream handling.
func (s *Store) MarkCitationsStale(sourceID string) ([][2]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var affected [][2]string
	for docID, doc := range s.documents {
		changed := false
		for si, sen := range doc.Sentences {
			for ci, cit := range sen.Citations {
				ev, ok := s.evidence[cit.EvidenceID]
				if !ok || ev.SourceID != sourceID {
					continue
				}
				if !cit.Stale {
					doc.Sentences[si].Citations[ci].Stale = true
					changed = true
					affected = append(affected, [2]string{docID, sen.ID})
				}
			}
		}
		if changed {
			doc.UpdatedAt = nowUTC()
			s.documents[docID] = doc
		}
	}
	if len(affected) > 0 {
		s.recordEvent("citations.stale", map[string]any{
			"source_id": sourceID, "count": len(affected),
		})
		if err := s.flushLocked(); err != nil {
			return nil, err
		}
	}
	return affected, nil
}

// ---- attachments ----

func (s *Store) PutAttachment(a Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attachments[a.ID] = a
	s.recordEvent("attachment.put", map[string]any{"attachment_id": a.ID, "source_id": a.SourceID})
	return s.flushLocked()
}

func (s *Store) GetAttachment(id string) (Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.attachments[id]
	if !ok {
		return Attachment{}, fmt.Errorf("%w: attachment %q", ErrNotFound, id)
	}
	return a, nil
}

// ---- events ----

func (s *Store) ListEvents() []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Event, len(s.events))
	copy(out, s.events)
	return out
}
