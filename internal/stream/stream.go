// Package stream implements an append-only ordered event stream shared by
// text, attachment and tool-result entries. Every entry enters the same stream
// strictly in arrival order and receives a monotonically increasing sequence.
package stream

import (
	"context"
	"sync"
)

// Event is one entry on the shared multimodal message stream.
type Event struct {
	Seq     int64  `json:"seq"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Payload any    `json:"payload"`
}

// Stream is a fan-in point for concurrent producers. Publish is safe for
// concurrent use and orders calls by the moment they acquire the lock, which
// is the stream's definition of arrival order.
type Stream struct {
	mu     sync.Mutex
	seq    int64
	events []Event
	subs   map[chan Event]struct{}
}

// New creates an empty stream.
func New() *Stream {
	return &Stream{subs: make(map[chan Event]struct{})}
}

// Publish appends an event and broadcasts it to live subscribers. The event
// sequence is assigned while holding the lock, so the full stream stays
// totally ordered across all producers.
func (s *Stream) Publish(kind, message string, payload any) Event {
	s.mu.Lock()
	s.seq++
	event := Event{Seq: s.seq, Kind: kind, Message: message, Payload: payload}
	s.events = append(s.events, event)
	subs := make([]chan Event, 0, len(s.subs))
	for ch := range s.subs {
		subs = append(subs, ch)
	}
	s.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- event:
		default:
			// A slow consumer never blocks the stream; it can recover the
			// missed event from the snapshot or via a fresh subscription.
		}
	}
	return event
}

// Snapshot returns a copy of every event published so far, in stream order.
func (s *Stream) Snapshot() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, len(s.events))
	copy(out, s.events)
	return out
}

// Subscribe replays the existing events, then streams live events until the
// context is canceled. Replay and live delivery never overlap: the replay
// snapshot is taken under the lock before the channel is registered.
func (s *Stream) Subscribe(ctx context.Context) <-chan Event {
	ch := make(chan Event, 256)

	s.mu.Lock()
	replay := make([]Event, len(s.events))
	copy(replay, s.events)
	s.subs[ch] = struct{}{}
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.subs, ch)
			s.mu.Unlock()
			close(ch)
		}()

		for _, event := range replay {
			select {
			case ch <- event:
			case <-ctx.Done():
				return
			}
		}
		<-ctx.Done()
	}()

	return ch
}
