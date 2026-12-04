// Package mock provides a local, deterministic stand-in for a real generative
// model. Fixed samples never leave the process, so evaluation runs fully
// offline and the number of model calls remains auditable.
package mock

import (
	"fmt"

	"hallucination-eval/internal/domain"
)

// Model answers samples from in-process fixtures instead of a remote service.
type Model struct {
	calls int
}

// New creates a mock model with a zero call counter.
func New() *Model {
	return &Model{}
}

// Generate returns the fixture answer for a sample. It counts one model call
// per sample and never performs network I/O.
func (m *Model) Generate(sample domain.Sample) (domain.MockAnswer, error) {
	m.calls++
	if sample.ID == "" {
		return domain.MockAnswer{}, fmt.Errorf("mock model: sample id is empty")
	}
	// The fixture samples already embed the (possibly flawed) answer that a
	// real model would have produced; the mock simply returns it.
	return sample.Answer, nil
}

// Calls reports how many samples were answered.
func (m *Model) Calls() int {
	return m.calls
}
