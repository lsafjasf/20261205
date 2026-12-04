package session

import (
	"sync"
	"time"
)

// Store is a concurrency-safe, versioned session holder. Every mutation
// bumps the version so an exporter can detect changes that happen while
// an export is in flight and emit a fresh snapshot.
type Store struct {
	mu      sync.RWMutex
	session Session
	version uint64
}

func NewStore(s Session) *Store {
	return &Store{session: s, version: 1}
}

// Version returns the current mutation counter.
func (st *Store) Version() uint64 {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.version
}

// Snapshot returns a deep copy of the session and the version it was
// taken at. The copy is safe to use without holding the lock.
func (st *Store) Snapshot() (Session, uint64) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return cloneSession(st.session), st.version
}

// AddMessage appends a message and bumps the version.
func (st *Store) AddMessage(m Message) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	st.session.Messages = append(st.session.Messages, m)
	st.version++
}

// UpdateMessageContent edits a message in place and bumps the version.
func (st *Store) UpdateMessageContent(id, content string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.session.Messages {
		if st.session.Messages[i].ID == id {
			st.session.Messages[i].Content = content
			st.version++
			return true
		}
	}
	return false
}

func cloneSession(s Session) Session {
	out := s
	out.Messages = make([]Message, len(s.Messages))
	for i, m := range s.Messages {
		nm := m
		nm.Citations = append([]Citation(nil), m.Citations...)
		nm.ToolCalls = append([]ToolCall(nil), m.ToolCalls...)
		out.Messages[i] = nm
	}
	return out
}
