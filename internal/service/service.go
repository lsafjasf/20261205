// Package service enforces real authorizations at request time. Every
// capability call consults the consent store live; tutorial progress is
// read for display only and can never satisfy an authorization check.
package service

import (
	"time"

	"consentflow/internal/catalog"
	"consentflow/internal/consent"
	"consentflow/internal/mock"
	"consentflow/internal/tutorial"
)

// Clock allows tests to control timestamps deterministically.
type Clock func() time.Time

// Service wires the catalog, both stores and the mock capabilities.
type Service struct {
	Catalog  *catalog.Catalog
	Consent  *consent.Store
	Tutorial *tutorial.Store
	WorkDir  string
	Now      Clock
}

// New builds a service with the real system clock as default.
func New(c *catalog.Catalog, grants *consent.Store, progress *tutorial.Store, workDir string) *Service {
	return &Service{
		Catalog:  c,
		Consent:  grants,
		Tutorial: progress,
		WorkDir:  workDir,
		Now:      func() time.Time { return time.Now() },
	}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// checkGranted is the single authorization chokepoint. It deliberately
// ignores tutorial state: completed tutorials must not imply consent.
func (s *Service) checkGranted(targetID string) error {
	if _, ok := s.Catalog.Target(targetID); !ok {
		return unknownTarget(targetID)
	}
	if s.Consent.IsGranted(targetID) {
		return nil
	}
	featureID, _ := s.Catalog.FeatureOfTarget(targetID)
	return &DeniedError{
		TargetID:     targetID,
		Reason:       "no explicit grant recorded (grant the target in settings first)",
		TutorialDone: s.Tutorial.IsCompleted(featureID),
	}
}

// ReadData executes a data capability after a live permission check.
func (s *Service) ReadData(targetID string) (mock.Result, error) {
	if err := s.checkGranted(targetID); err != nil {
		return mock.Result{}, err
	}
	return mock.ReadData(targetID)
}

// RunModel executes a mock model capability after a live permission
// check. Revoking the target takes effect on the very next call.
func (s *Service) RunModel(targetID, input string) (mock.Result, error) {
	if err := s.checkGranted(targetID); err != nil {
		return mock.Result{}, err
	}
	return mock.RunModel(targetID, input)
}

// RunAction executes an irreversible mock action after a live
// permission check.
func (s *Service) RunAction(targetID string) (mock.Result, error) {
	if err := s.checkGranted(targetID); err != nil {
		return mock.Result{}, err
	}
	return mock.RunAction(targetID, s.WorkDir, s.now())
}

// GrantTarget persists a real, per-target authorization.
func (s *Service) GrantTarget(targetID, reason string) error {
	if _, ok := s.Catalog.Target(targetID); !ok {
		return unknownTarget(targetID)
	}
	return s.Consent.Grant(targetID, reason, s.now())
}

// RevokeTarget removes a real authorization immediately.
func (s *Service) RevokeTarget(targetID, reason string) error {
	if _, ok := s.Catalog.Target(targetID); !ok {
		return unknownTarget(targetID)
	}
	return s.Consent.Revoke(targetID, reason, s.now())
}

// RecordTutorialView marks one explanation page as read. It writes only
// to the tutorial JSON file and never touches authorizations.
func (s *Service) RecordTutorialView(featureID, pageID string) error {
	if _, ok := s.Catalog.Feature(featureID); !ok {
		return unknownFeature(featureID)
	}
	return s.Tutorial.RecordView(featureID, pageID, s.now())
}

// CompleteTutorial marks the explanation material as read. Completion
// remains strictly separate from consent.
func (s *Service) CompleteTutorial(featureID string) error {
	if _, ok := s.Catalog.Feature(featureID); !ok {
		return unknownFeature(featureID)
	}
	return s.Tutorial.MarkCompleted(featureID, s.now())
}

// DeferTutorial records "set up later" without granting anything.
func (s *Service) DeferTutorial(featureID string) error {
	if _, ok := s.Catalog.Feature(featureID); !ok {
		return unknownFeature(featureID)
	}
	return s.Tutorial.Defer(featureID, s.now())
}
