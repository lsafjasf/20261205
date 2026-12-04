package simulator

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"content.safety/simulator/internal/model"
	"content.safety/simulator/internal/policy"
	"content.safety/simulator/internal/snapshot"
)

var (
	ErrChangeNotFound = errors.New("changed sample not found")
	ErrNotHighRisk    = errors.New("sample is not a high-risk change")
	ErrReleased       = errors.New("snapshot is already released")
)

type ReviewRequiredError struct {
	SampleIDs []string
}

func (e *ReviewRequiredError) Error() string {
	return fmt.Sprintf("high-risk changes require review: %s", strings.Join(e.SampleIDs, ", "))
}

type Service struct {
	samples    []model.Sample
	classifier Classifier
	oldPolicy  policy.Policy
	newPolicy  policy.Policy
	store      *snapshot.Store
	now        func() time.Time
	mu         sync.Mutex
}

func NewService(
	samples []model.Sample,
	classifier Classifier,
	oldPolicy policy.Policy,
	newPolicy policy.Policy,
	store *snapshot.Store,
) (*Service, error) {
	if len(samples) == 0 {
		return nil, errors.New("at least one fixed sample is required")
	}
	if classifier == nil {
		return nil, errors.New("classifier is required")
	}
	if store == nil {
		return nil, errors.New("snapshot store is required")
	}
	if err := oldPolicy.Validate(); err != nil {
		return nil, fmt.Errorf("validate old policy: %w", err)
	}
	if err := newPolicy.Validate(); err != nil {
		return nil, fmt.Errorf("validate new policy: %w", err)
	}
	if oldPolicy.Ref.Version == newPolicy.Ref.Version {
		return nil, errors.New("old and new policies must have distinct versions")
	}
	copied := make([]model.Sample, len(samples))
	copy(copied, samples)
	return &Service{
		samples:    copied,
		classifier: classifier,
		oldPolicy:  oldPolicy,
		newPolicy:  newPolicy,
		store:      store,
		now:        time.Now,
	}, nil
}

func (s *Service) Run() (*model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now().UTC()
	changes, highRiskIDs := compare(s.samples, s.classifier, s.oldPolicy, s.newPolicy)
	run := &model.Snapshot{
		ID:          runID(now),
		CreatedAt:   now,
		OldPolicy:   s.oldPolicy.Ref,
		NewPolicy:   s.newPolicy.Ref,
		Summary:     model.Summary{SampleCount: len(s.samples)},
		Changes:     changes,
		HighRiskIDs: highRiskIDs,
		Release:     model.ReleaseState{Status: "awaiting_review"},
	}
	run.RecalculateSummary()
	s.refreshReleaseStatus(run)
	if err := s.store.Save(run); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) Get(id string) (*model.Snapshot, error) {
	return s.store.Load(id)
}

func (s *Service) List() ([]*model.Snapshot, error) {
	return s.store.List()
}

func (s *Service) Review(runID, sampleID, reviewer, note string) (*model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	run, err := s.store.Load(runID)
	if err != nil {
		return nil, err
	}
	if run.Release.Status == "released" {
		return nil, ErrReleased
	}
	index := -1
	for i := range run.Changes {
		if run.Changes[i].SampleID == sampleID {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, ErrChangeNotFound
	}
	if !run.Changes[index].HighRisk {
		return nil, ErrNotHighRisk
	}
	if strings.TrimSpace(reviewer) == "" {
		reviewer = "release-reviewer"
	}
	now := s.now().UTC()
	run.Changes[index].Review = &model.Review{
		SampleID:   sampleID,
		Reviewer:   strings.TrimSpace(reviewer),
		Note:       strings.TrimSpace(note),
		ReviewedAt: now,
	}
	run.RecalculateSummary()
	s.refreshReleaseStatus(run)
	if err := s.store.Save(run); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) Release(runID, releasedBy string) (*model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	run, err := s.store.Load(runID)
	if err != nil {
		return nil, err
	}
	if run.Release.Status == "released" {
		return run, nil
	}
	unreviewed := make([]string, 0)
	for i := range run.Changes {
		change := &run.Changes[i]
		if change.HighRisk && change.Review == nil {
			unreviewed = append(unreviewed, change.SampleID)
		}
	}
	if len(unreviewed) > 0 {
		return nil, &ReviewRequiredError{SampleIDs: unreviewed}
	}
	if strings.TrimSpace(releasedBy) == "" {
		releasedBy = "release-manager"
	}
	now := s.now().UTC()
	run.Release.Status = "released"
	run.Release.ReleasedAt = &now
	run.Release.ReleasedBy = strings.TrimSpace(releasedBy)
	if err := s.store.Save(run); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) refreshReleaseStatus(run *model.Snapshot) {
	if run.Release.Status == "released" {
		return
	}
	for i := range run.Changes {
		if run.Changes[i].HighRisk && run.Changes[i].Review == nil {
			run.Release.Status = "awaiting_review"
			return
		}
	}
	run.Release.Status = "ready"
}

func runID(now time.Time) string {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "sim-" + now.Format("20060102T150405.000000000Z")
	}
	return "sim-" + now.Format("20060102T150405.000000000Z") + "-" + hex.EncodeToString(suffix[:])
}
