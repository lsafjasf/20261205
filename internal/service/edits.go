package service

import (
	"fmt"

	"promptmatrix/internal/matrix"
	"promptmatrix/internal/store"
)

// syncResults ensures every combination has a result row and removes rows
// for combinations that no longer exist. Confirmed rows are preserved.
func syncResults(m *matrix.Matrix) {
	existing := m.ResultByKey()
	next := make([]*matrix.Result, 0, len(m.Combos()))
	for _, c := range m.Combos() {
		if r, ok := existing[c.Key()]; ok {
			next = append(next, r)
			continue
		}
		next = append(next, &matrix.Result{
			Combo:  c,
			Status: matrix.StatusPending,
		})
	}
	m.Results = next
}

// saveLocked persists the matrix, snapshots a new version and audits it.
func (s *Service) saveLocked(actor, action, reason string, m *matrix.Matrix) (int, error) {
	m.UpdatedAt = s.stamp()
	if err := s.Store.SaveMatrix(m); err != nil {
		return 0, err
	}
	version, err := s.Store.LatestVersion()
	if err != nil {
		return 0, err
	}
	snap, err := s.Store.SaveVersion(version+1, reason, m)
	if err != nil {
		return 0, err
	}
	if err := s.Store.AppendEvent(store.Event{
		At:      s.now(),
		Action:  action,
		Actor:   actor,
		Version: snap.Version,
		ToHash:  snap.Hash,
		Detail:  reason,
	}); err != nil {
		return 0, err
	}
	return snap.Version, nil
}

// UpdateMatrix replaces the editable structure (template, inputs, languages,
// models) and reconciles result rows. Existing confirmed rows survive.
func (s *Service) UpdateMatrix(actor string, incoming *matrix.Matrix) (int, *matrix.Matrix, error) {
	s.Store.Lock()
	defer s.Store.Unlock()

	m, err := s.Store.LoadMatrix()
	if err != nil {
		return 0, nil, err
	}
	m.Template = incoming.Template
	m.Inputs = incoming.Inputs
	m.Languages = incoming.Languages
	m.Models = incoming.Models
	if m.Inputs == nil {
		m.Inputs = []matrix.InputSet{}
	}
	syncResults(m)
	version, err := s.saveLocked(actor, store.ActionSampleUpdate,
		"matrix structure/template updated; run affected combinations", m)
	if err != nil {
		return 0, nil, err
	}
	return version, m, nil
}

// UpdateSample changes one combination's expected output. The basis hash is
// invalidated so the next incremental run picks up exactly this combination.
func (s *Service) UpdateSample(actor, key, expected string) (int, error) {
	s.Store.Lock()
	defer s.Store.Unlock()

	m, err := s.Store.LoadMatrix()
	if err != nil {
		return 0, err
	}
	r, ok := m.ResultByKey()[key]
	if !ok {
		return 0, fmt.Errorf("unknown combination key %q", key)
	}
	r.Expected = expected
	r.BasisHash = ""
	r.Status = matrix.StatusPending
	return s.saveLocked(actor, store.ActionSampleUpdate,
		fmt.Sprintf("expected output updated for %s", key), m)
}

// Confirm marks a result as human-reviewed. Manual confirmations are never
// overwritten by batch runs and are recorded in the JSON audit trail.
func (s *Service) Confirm(actor, key, note string) error {
	s.Store.Lock()
	defer s.Store.Unlock()

	m, err := s.Store.LoadMatrix()
	if err != nil {
		return err
	}
	r, ok := m.ResultByKey()[key]
	if !ok {
		return fmt.Errorf("unknown combination key %q", key)
	}
	r.Confirmed = true
	r.ConfirmedBy = actor
	r.ConfirmedAt = s.stamp()
	r.ConfirmNote = note
	m.UpdatedAt = s.stamp()
	if err := s.Store.SaveMatrix(m); err != nil {
		return err
	}
	return s.Store.AppendEvent(store.Event{
		At:     s.now(),
		Action: store.ActionConfirm,
		Actor:  actor,
		Combos: []string{key},
		Detail: note,
	})
}
