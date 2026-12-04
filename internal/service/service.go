// Package service holds the business logic on top of the matrix store and
// the local mock provider.
package service

import (
	"errors"
	"fmt"
	"time"

	"promptmatrix/internal/matrix"
	"promptmatrix/internal/mock"
	"promptmatrix/internal/store"
)

// ErrBlocking means pre-run checks found blocking issues.
var ErrBlocking = errors.New("pre-run checks failed")

// Service executes matrix operations under the store lock.
type Service struct {
	Store *store.Store
	Mock  *mock.Provider
	now   func() time.Time
}

// New constructs a Service with the real clock.
func New(st *store.Store, mp *mock.Provider) *Service {
	return &Service{Store: st, Mock: mp, now: time.Now}
}

func (s *Service) stamp() string { return s.now().UTC().Format(time.RFC3339) }

// RunSummary reports what a run did.
type RunSummary struct {
	Report           *matrix.Report `json:"report"`
	Ran              []string       `json:"ran"`
	SkippedConfirmed []string       `json:"skippedConfirmed"`
	Failed           []string       `json:"failed"`
}

// Run executes the given combination keys (all combos when keys is empty).
// Confirmed results are never overwritten unless force is true.
func (s *Service) Run(actor string, keys []string, force bool, reason string) (*matrix.Matrix, *RunSummary, error) {
	s.Store.Lock()
	defer s.Store.Unlock()

	m, err := s.Store.LoadMatrix()
	if err != nil {
		return nil, nil, err
	}
	report := m.Check()
	summary := &RunSummary{
		Report:           report,
		Ran:              []string{},
		SkippedConfirmed: []string{},
		Failed:           []string{},
	}
	if !report.OK {
		return m, summary, ErrBlocking
	}

	targets, err := resolveKeys(m, keys)
	if err != nil {
		return nil, nil, err
	}
	results := m.ResultByKey()
	inputs := m.InputByKey()

	for _, c := range targets {
		r := results[c.Key()]
		if r.Confirmed && !force {
			summary.SkippedConfirmed = append(summary.SkippedConfirmed, c.Key())
			continue
		}
		if r.Confirmed && force {
			r.Confirmed = false
			r.ConfirmedBy = ""
			r.ConfirmedAt = ""
			r.ConfirmNote = ""
		}
		prompt, err := s.Mock.Render(m.Template.Body,
			matrix.RenderVars(inputs[c.InputID], c))
		if err != nil {
			return nil, nil, fmt.Errorf("combo %s: %w", c.Key(), err)
		}
		r.Actual = s.Mock.Respond(c, prompt)
		r.LastRunAt = s.stamp()
		r.Runs++
		r.BasisHash = matrix.BasisHash(m.Template, inputs[c.InputID], c.Language, c.Model, r.Expected)
		if r.Actual == r.Expected {
			r.Status = matrix.StatusPass
		} else {
			r.Status = matrix.StatusFail
			summary.Failed = append(summary.Failed, c.Key())
		}
		summary.Ran = append(summary.Ran, c.Key())
	}

	m.UpdatedAt = s.stamp()
	if err := s.Store.SaveMatrix(m); err != nil {
		return nil, nil, err
	}
	version, _ := s.Store.LatestVersion()
	snap, err := s.Store.SaveVersion(version+1, reason, m)
	if err != nil {
		return nil, nil, err
	}
	_ = s.Store.AppendEvent(store.Event{
		At:      s.now(),
		Action:  reason,
		Actor:   actor,
		Combos:  summary.Ran,
		Version: snap.Version,
		ToHash:  snap.Hash,
		Detail: fmt.Sprintf("ran=%d skipped_confirmed=%d failed=%d",
			len(summary.Ran), len(summary.SkippedConfirmed), len(summary.Failed)),
	})
	if len(summary.SkippedConfirmed) > 0 {
		_ = s.Store.AppendEvent(store.Event{
			At:     s.now(),
			Action: store.ActionConfirmProtected,
			Actor:  actor,
			Combos: summary.SkippedConfirmed,
			Detail: "batch run left manually confirmed results untouched",
		})
	}
	return m, summary, nil
}

// RerunAffected reruns only combinations whose basis changed since last run.
func (s *Service) RerunAffected(actor string) (*matrix.Matrix, *RunSummary, error) {
	s.Store.Lock()
	m, err := s.Store.LoadMatrix()
	s.Store.Unlock()
	if err != nil {
		return nil, nil, err
	}
	return s.Run(actor, m.AffectedCombos(), false, store.ActionRerun)
}

func resolveKeys(m *matrix.Matrix, keys []string) ([]matrix.Combo, error) {
	all := m.Combos()
	if len(keys) == 0 {
		return all, nil
	}
	wanted := map[string]bool{}
	for _, k := range keys {
		wanted[k] = true
	}
	out := []matrix.Combo{}
	for _, c := range all {
		if wanted[c.Key()] {
			out = append(out, c)
			delete(wanted, c.Key())
		}
	}
	if len(wanted) > 0 {
		for k := range wanted {
			return nil, fmt.Errorf("unknown combination key %q", k)
		}
	}
	return out, nil
}
