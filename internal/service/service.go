package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/lsafjasf/unit-econ/internal/domain"
	"github.com/lsafjasf/unit-econ/internal/engine"
	"github.com/lsafjasf/unit-econ/internal/mock"
	"github.com/lsafjasf/unit-econ/internal/store"
)

// Service orchestrates the JSON store, mock cost filler and aggregation engine.
type Service struct {
	store *store.Store
	clock func() time.Time
}

// New constructs a service over the given store.
func New(st *store.Store) *Service {
	return &Service{store: st, clock: func() time.Time { return time.Now().UTC() }}
}

// SeedMockLedger loads the deterministic sample ledger when the store is empty.
func (s *Service) SeedMockLedger() error {
	if len(s.store.EventsCopy()) > 0 {
		return nil
	}
	for _, event := range mock.SampleEvents() {
		if err := s.store.AddEvent(event); err != nil {
			return err
		}
	}

	missing := mock.SampleMissingEventIDs()
	for _, event := range s.store.EventsCopy() {
		if missing[event.EventID] {
			continue
		}
		token := mock.TokenCostCents(event.ModelID, event.InputTokens, event.OutputTokens)
		tool := mock.ToolCostCents(event.FunctionID, event.ToolCalls)
		cache := mock.CacheCostCents(event.ModelID, event.CacheState, event.InputTokens)

		cost := domain.CostRecord{
			EventID:    event.EventID,
			Period:     event.Period,
			TokenCents: &token,
			ToolCents:  &tool,
			CacheCents: &cache,
			Estimated:  true,
			Source:     "local-mock",
			ReceivedAt: event.Period + "T00:00:00Z",
		}
		if err := s.attachZeroVouchers(event, &cost); err != nil {
			return err
		}
		if err := s.store.PutEstimatedCost(cost); err != nil {
			return err
		}
	}
	_, fillErr := s.FillMissingCosts()
	return fillErr
}

func (s *Service) registerVoucher(voucher domain.Voucher) (domain.Voucher, error) {
	if !s.store.VoucherExists(voucher.ID) {
		if err := s.store.AddVoucher(voucher); err != nil {
			return domain.Voucher{}, err
		}
	}
	return voucher, nil
}

// FillMissingCosts generates deterministic local mock estimates for every
// event lacking a complete cost record. Missing costs are never zeroed: the
// estimator enforces positive amounts and marks every row as estimated.
func (s *Service) FillMissingCosts() (FilledReport, error) {
	report := FilledReport{MissingBefore: s.store.MissingCosts()}
	for _, gap := range report.MissingBefore {
		event, err := s.findEvent(gap.EventID)
		if err != nil {
			return report, err
		}
		estimated := mock.EstimateCost(event)
		estimated.ReceivedAt = s.clock().Format(time.RFC3339)
		if err := s.attachZeroVouchers(event, &estimated); err != nil {
			return report, err
		}
		if err := s.store.PutEstimatedCost(estimated); err != nil {
			return report, err
		}
		report.FilledEventIDs = append(report.FilledEventIDs, event.EventID)
	}
	report.MissingAfter = s.store.MissingCosts()
	return report, nil
}

// attachZeroVouchers registers real mock evidence for every legitimately zero
// cost line, so zero amounts always carry a voucher at ingestion time.
func (s *Service) attachZeroVouchers(event domain.UsageEvent, cost *domain.CostRecord) error {
	kinds := []string{}
	if cost.ToolCents != nil && *cost.ToolCents == 0 {
		kinds = append(kinds, "tool")
	}
	if cost.CacheCents != nil && *cost.CacheCents == 0 {
		kinds = append(kinds, "cache")
	}
	if cost.TokenCents != nil && *cost.TokenCents == 0 {
		kinds = append(kinds, "token")
	}
	for _, kind := range kinds {
		voucher, err := s.registerVoucher(mock.VoucherForZero(event, kind))
		if err != nil {
			return err
		}
		cost.VoucherIDs = append(cost.VoucherIDs, voucher.ID)
	}
	return nil
}

func (s *Service) findEvent(id string) (domain.UsageEvent, error) {
	for _, event := range s.store.EventsCopy() {
		if event.EventID == id {
			return event, nil
		}
	}
	return domain.UsageEvent{}, fmt.Errorf("%w: event %s", store.ErrNotFound, id)
}

// FilledReport documents which missing rows the local mock replaced.
type FilledReport struct {
	MissingBefore  []domain.MissingCost `json:"missing_before"`
	FilledEventIDs []string             `json:"filled_event_ids"`
	MissingAfter   []domain.MissingCost `json:"missing_after"`
}

// IngestCost stores a real cost record. If the event was already covered by a
// saved snapshot, the record is treated as late and a new immutable snapshot
// version is created while the previous snapshot file remains on disk.
func (s *Service) IngestCost(cost domain.CostRecord) (IngestReport, error) {
	result, err := s.store.AddCost(cost)
	if err != nil {
		return IngestReport{}, err
	}
	report := IngestReport{Cost: result.Cost, Late: result.IsLate, ReplacedEstimate: result.Replacing}

	if result.IsLate {
		snap, err := s.createSnapshot("late-cost:" + result.Cost.EventID)
		if err != nil {
			return report, err
		}
		report.NewSnapshotVersion = snap.Version
	}
	return report, nil
}

// IngestReport is the auditable result of one cost ingestion.
type IngestReport struct {
	Cost               domain.CostRecord `json:"cost"`
	Late               bool              `json:"late"`
	ReplacedEstimate   bool              `json:"replaced_estimate"`
	NewSnapshotVersion int               `json:"new_snapshot_version,omitempty"`
}

// CreateSnapshot aggregates the current ledger and persists an immutable
// JSON snapshot, refusing to proceed while any cost is still missing.
func (s *Service) CreateSnapshot(trigger string) (store.Snapshot, error) {
	return s.createSnapshot(trigger)
}

func (s *Service) createSnapshot(trigger string) (store.Snapshot, error) {
	if missing := s.store.MissingCosts(); len(missing) > 0 {
		return store.Snapshot{}, engine.ErrMissingCost{EventIDs: missingIDs(missing)}
	}
	result, err := engine.Aggregate(s.store.EventsCopy(), s.store.CostsCopy(), s.store.VouchersCopy())
	if err != nil {
		return store.Snapshot{}, err
	}
	events := s.store.EventsCopy()
	period := ""
	if len(events) > 0 {
		period = events[0].Period
	}
	lateIDs := []string{}
	if trigger != "" && len(trigger) > 10 && trigger[:10] == "late-cost:" {
		lateIDs = append(lateIDs, trigger[10:])
	}
	snap := store.Snapshot{
		Version:        s.store.CurrentVersion() + 1,
		Period:         period,
		CreatedAt:      s.clock().Format(time.RFC3339),
		Trigger:        trigger,
		LateEventIDs:   lateIDs,
		Rows:           result.Rows,
		Total:          result.Total,
		EstimatedCount: result.EstimatedCount,
	}
	return s.store.SaveSnapshot(snap)
}

func missingIDs(missing []domain.MissingCost) []string {
	ids := make([]string, 0, len(missing))
	for _, gap := range missing {
		ids = append(ids, gap.EventID)
	}
	return ids
}

// LatestResult returns the newest verified snapshot plus verification status.
func (s *Service) LatestResult() (LatestResult, error) {
	snap, err := s.store.LatestSnapshot()
	if err != nil {
		return LatestResult{}, err
	}
	verifyErr := s.store.VerifySnapshot(snap.Version)
	return LatestResult{Snapshot: snap, Verified: verifyErr == nil, VerifyError: errText(verifyErr)}, nil
}

// LatestResult is the service payload behind the unit-economics page.
type LatestResult struct {
	Snapshot    store.Snapshot `json:"snapshot"`
	Verified    bool           `json:"verified"`
	VerifyError string         `json:"verify_error,omitempty"`
}

// Verify re-checks one snapshot version from its on-disk JSON file.
func (s *Service) Verify(version int) (VerifyReport, error) {
	if err := s.store.VerifySnapshot(version); err != nil {
		return VerifyReport{Version: version, Verified: false, Error: err.Error()}, nil
	}
	return VerifyReport{Version: version, Verified: true}, nil
}

// VerifyReport describes a snapshot verification outcome.
type VerifyReport struct {
	Version  int    `json:"version"`
	Verified bool   `json:"verified"`
	Error    string `json:"error,omitempty"`
}

// EnsureSnapshot creates the initial snapshot when none exists yet.
func (s *Service) EnsureSnapshot() (store.Snapshot, error) {
	if s.store.CurrentVersion() > 0 {
		return s.store.LatestSnapshot()
	}
	return s.createSnapshot("initial")
}

// IsNotFound exposes the store sentinel to HTTP handlers.
func IsNotFound(err error) bool { return errors.Is(err, store.ErrNotFound) }

// IsValidation exposes the store validation sentinel to HTTP handlers.
func IsValidation(err error) bool { return errors.Is(err, store.ErrValidation) }

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Store accessors used by the HTTP layer.

// AddEvent validates and stores one usage event.
func (s *Service) AddEvent(event domain.UsageEvent) error { return s.store.AddEvent(event) }

// AddVoucher registers real evidence for zero-cost lines.
func (s *Service) AddVoucher(voucher domain.Voucher) error { return s.store.AddVoucher(voucher) }

// MissingCosts reports any event lacking a complete cost record.
func (s *Service) MissingCosts() []domain.MissingCost { return s.store.MissingCosts() }

// ReadSnapshot loads any historical immutable snapshot.
func (s *Service) ReadSnapshot(version int) (store.Snapshot, error) {
	return s.store.ReadSnapshot(version)
}

// Manifest returns the append-only snapshot index.
func (s *Service) Manifest() store.Manifest { return s.store.ManifestCopy() }

// Vouchers returns all registered vouchers.
func (s *Service) Vouchers() map[string]domain.Voucher { return s.store.VouchersCopy() }

// Dir returns the JSON data directory used by the store.
func (s *Service) Dir() string { return s.store.Dir() }
