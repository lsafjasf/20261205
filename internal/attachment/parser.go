package attachment

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Parser parses an attachment into a structured view. The implementation is
// fully local: no network or external service is involved.
type Parser interface {
	Parse(ctx context.Context, att *Attachment) (*ParseView, error)
}

// FailureMode tells the mock parser how an attachment should behave.
type FailureMode string

const (
	// ModeOK always parses successfully.
	ModeOK FailureMode = "ok"
	// ModeFlaky fails on the first attempt and succeeds on the next one,
	// demonstrating the recoverable state and partial retry path.
	ModeFlaky FailureMode = "flaky"
	// ModeBroken fails on every attempt.
	ModeBroken FailureMode = "broken"
)

// MockParser is the local attachment parse service.
type MockParser struct {
	mu      sync.Mutex
	modes   map[string]FailureMode
	attempt map[string]int
	delay   time.Duration
}

// NewMockParser builds a parser whose default delay is short enough for demos.
func NewMockParser(delay time.Duration) *MockParser {
	return &MockParser{
		modes:   make(map[string]FailureMode),
		attempt: make(map[string]int),
		delay:   delay,
	}
}

// SetMode registers deterministic behavior for an attachment id.
func (p *MockParser) SetMode(id string, mode FailureMode) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.modes[id] = mode
}

// Attempts reports how many parse attempts an attachment has received.
func (p *MockParser) Attempts(id string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.attempt[id]
}

// Parse simulates local parsing latency and deterministic failure modes.
func (p *MockParser) Parse(ctx context.Context, att *Attachment) (*ParseView, error) {
	p.mu.Lock()
	att.Attempts++
	p.attempt[att.ID] = att.Attempts
	mode := p.modes[att.ID]
	attempt := att.Attempts
	delay := p.delay
	p.mu.Unlock()

	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	switch mode {
	case ModeBroken:
		return nil, fmt.Errorf("mock parse: %s is corrupt and cannot be recovered", att.Name)
	case ModeFlaky:
		if attempt == 1 {
			return nil, errors.New("mock parse: transient upstream timeout")
		}
	}

	return &ParseView{
		Summary:  fmt.Sprintf("local mock view of %s (%d bytes)", att.Name, len(att.Content)),
		MIME:     "mock/" + att.Kind,
		Bytes:    len(att.Content),
		Duration: delay.String(),
	}, nil
}
