package service

import (
	"fmt"

	"promptmatrix/internal/store"
)

// Rollback restores matrix state from a stored version. The current state is
// snapshotted first so the rollback itself can be undone. Every rollback is
// recorded in the JSON audit trail.
func (s *Service) Rollback(actor string, targetVersion int) (int, error) {
	s.Store.Lock()
	defer s.Store.Unlock()

	current, err := s.Store.LoadMatrix()
	if err != nil {
		return 0, err
	}
	fromHash := current.UpdatedAt

	target, err := s.Store.LoadVersion(targetVersion)
	if err != nil {
		return 0, err
	}

	latest, err := s.Store.LatestVersion()
	if err != nil {
		return 0, err
	}
	backup, err := s.Store.SaveVersion(latest+1,
		fmt.Sprintf("pre-rollback backup before restoring v%d", targetVersion), current)
	if err != nil {
		return 0, err
	}

	restored := target.Matrix
	restored.UpdatedAt = s.stamp()
	if err := s.Store.SaveMatrix(restored); err != nil {
		return 0, err
	}
	snap, err := s.Store.SaveVersion(backup.Version+1,
		fmt.Sprintf("rollback to v%d", targetVersion), restored)
	if err != nil {
		return 0, err
	}
	if err := s.Store.AppendEvent(store.Event{
		At:       s.now(),
		Action:   store.ActionRollback,
		Actor:    actor,
		Version:  snap.Version,
		FromHash: fromHash,
		ToHash:   snap.Hash,
		Detail:   fmt.Sprintf("restored version %d", targetVersion),
	}); err != nil {
		return 0, err
	}
	return snap.Version, nil
}
