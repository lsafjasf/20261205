package store

import (
	"fmt"
	"strings"
	"time"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

func validateEvent(event domain.UsageEvent) error {
	missing := []string{}
	if strings.TrimSpace(event.EventID) == "" {
		missing = append(missing, "event_id")
	}
	if strings.TrimSpace(event.TenantID) == "" {
		missing = append(missing, "tenant_id")
	}
	if strings.TrimSpace(event.FunctionID) == "" {
		missing = append(missing, "function_id")
	}
	if strings.TrimSpace(event.ModelID) == "" {
		missing = append(missing, "model_id")
	}
	if !domain.ValidCacheState(event.CacheState) {
		missing = append(missing, "cache_state")
	}
	if strings.TrimSpace(event.Period) == "" {
		missing = append(missing, "period")
	}
	if event.InputTokens < 0 || event.OutputTokens < 0 || event.RevenueCents < 0 {
		return fmt.Errorf("%w: negative token or revenue value", ErrValidation)
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: missing fields %s", ErrValidation, strings.Join(missing, ","))
	}
	return nil
}

// AddEvent inserts a usage event; duplicate event ids are rejected.
func (s *Store) AddEvent(event domain.UsageEvent) error {
	if err := validateEvent(event); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.events[event.EventID]; exists {
		return fmt.Errorf("%w: event %s", ErrAlreadyExists, event.EventID)
	}
	s.events[event.EventID] = event
	return s.flushEvents()
}

// AddVoucher registers real evidence referenced by zero-cost ledger lines.
func (s *Store) AddVoucher(voucher domain.Voucher) error {
	if strings.TrimSpace(voucher.ID) == "" || strings.TrimSpace(voucher.EventID) == "" ||
		strings.TrimSpace(voucher.IssuedBy) == "" || strings.TrimSpace(voucher.DocumentNo) == "" {
		return fmt.Errorf("%w: voucher requires id, event_id, issued_by and document_no", ErrValidation)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.vouchers[voucher.ID]; exists {
		return fmt.Errorf("%w: voucher %s", ErrAlreadyExists, voucher.ID)
	}
	s.vouchers[voucher.ID] = voucher
	return s.flushVouchers()
}

// VoucherExists reports whether a voucher id has real evidence on file.
func (s *Store) VoucherExists(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.vouchers[id]
	return ok
}

// CostIngestResult tells the caller whether a cost triggered late handling.
type CostIngestResult struct {
	Cost      domain.CostRecord
	IsLate    bool
	Replacing bool
}

// AddCost ingests a real cost ledger entry. Rules:
//   - absent (nil) amounts stay absent and are never coerced to zero;
//   - negative amounts are rejected;
//   - an explicit zero amount must reference a registered voucher;
//   - an entry whose event is already part of a saved snapshot is "late":
//     the prior snapshot file remains untouched and a new version is required.
func (s *Store) AddCost(cost domain.CostRecord) (CostIngestResult, error) {
	if strings.TrimSpace(cost.EventID) == "" {
		return CostIngestResult{}, fmt.Errorf("%w: event_id is required", ErrValidation)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	event, ok := s.events[cost.EventID]
	if !ok {
		return CostIngestResult{}, fmt.Errorf("%w: event %s", ErrNotFound, cost.EventID)
	}
	if err := s.validateCostLocked(cost); err != nil {
		return CostIngestResult{}, err
	}
	if cost.Period == "" {
		cost.Period = event.Period
	}
	if cost.ReceivedAt == "" {
		cost.ReceivedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if cost.ReportingKey == "" {
		cost.ReportingKey = cost.Period + "|" + event.TenantID
	}

	_, replacing := s.costs[cost.EventID]
	cost.Estimated = false
	if cost.Source == "" {
		cost.Source = "vendor-billing"
	}
	isLate := s.manifest.CurrentVersion > 0
	s.costs[cost.EventID] = cost
	if err := s.flushCosts(); err != nil {
		return CostIngestResult{}, err
	}
	return CostIngestResult{Cost: cost, IsLate: isLate, Replacing: replacing}, nil
}

// PutEstimatedCost is used by the local mock to fill missing costs; it never
// overwrites a real (non-estimated) ledger entry.
func (s *Store) PutEstimatedCost(cost domain.CostRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.costs[cost.EventID]; ok && !existing.Estimated {
		return fmt.Errorf("%w: real cost already present for %s", ErrValidation, cost.EventID)
	}
	if err := s.validateCostLocked(cost); err != nil {
		return err
	}
	s.costs[cost.EventID] = cost
	return s.flushCosts()
}

func (s *Store) validateCostLocked(cost domain.CostRecord) error {
	zeroLines := []string{}
	validate := func(name string, amount *int64) error {
		if amount == nil {
			return nil
		}
		if *amount < 0 {
			return fmt.Errorf("%w: negative %s", ErrValidation, name)
		}
		if *amount == 0 {
			zeroLines = append(zeroLines, name)
		}
		return nil
	}
	if err := validate("token_cents", cost.TokenCents); err != nil {
		return err
	}
	if err := validate("tool_cents", cost.ToolCents); err != nil {
		return err
	}
	if err := validate("cache_cents", cost.CacheCents); err != nil {
		return err
	}
	for _, voucherID := range cost.VoucherIDs {
		if _, ok := s.vouchers[voucherID]; !ok {
			return fmt.Errorf("%w: zero cost requires real voucher %s", ErrValidation, voucherID)
		}
	}
	if len(zeroLines) > 0 && len(cost.VoucherIDs) == 0 {
		return fmt.Errorf("%w: explicit zero cost for %s requires a registered voucher",
			ErrValidation, strings.Join(zeroLines, ","))
	}
	return nil
}
