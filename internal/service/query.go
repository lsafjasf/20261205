package service

import (
	"promptmatrix/internal/matrix"
	"promptmatrix/internal/store"
)

// Snapshot returns the current matrix together with its pre-run report.
func (s *Service) Snapshot() (*matrix.Matrix, *matrix.Report, error) {
	s.Store.Lock()
	defer s.Store.Unlock()
	m, err := s.Store.LoadMatrix()
	if err != nil {
		return nil, nil, err
	}
	return m, m.Check(), nil
}

// Versions lists stored version snapshots (newest first).
func (s *Service) Versions() ([]store.Snapshot, error) {
	s.Store.Lock()
	defer s.Store.Unlock()
	return s.Store.ListVersions()
}

// AuditTrail returns the JSON audit events (manual confirmations, rollbacks,
// runs, sample updates and exports).
func (s *Service) AuditTrail() ([]store.Event, error) {
	s.Store.Lock()
	defer s.Store.Unlock()
	return s.Store.LoadEvents()
}
