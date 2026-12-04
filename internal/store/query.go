package store

import (
	"sort"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

// EventsCopy returns all usage events ordered by event id.
func (s *Store) EventsCopy() []domain.UsageEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.UsageEvent, 0, len(s.events))
	for _, event := range s.events {
		out = append(out, event)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EventID < out[j].EventID })
	return out
}

// CostsCopy returns all cost records keyed by event id.
func (s *Store) CostsCopy() map[string]domain.CostRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]domain.CostRecord, len(s.costs))
	for id, cost := range s.costs {
		out[id] = cost
	}
	return out
}

// VouchersCopy returns all registered vouchers keyed by voucher id.
func (s *Store) VouchersCopy() map[string]domain.Voucher {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]domain.Voucher, len(s.vouchers))
	for id, voucher := range s.vouchers {
		out[id] = voucher
	}
	return out
}

// MissingCosts lists events that have no cost record or an incomplete one
// (a nil amount). Missing rows are reported explicitly, never treated as 0.
func (s *Store) MissingCosts() []domain.MissingCost {
	s.mu.RLock()
	defer s.mu.RUnlock()
	missing := []domain.MissingCost{}
	for _, event := range s.events {
		cost, ok := s.costs[event.EventID]
		if !ok {
			missing = append(missing, domain.MissingCost{
				EventID: event.EventID, Period: event.Period, Reason: "no_cost_record",
			})
			continue
		}
		parts := []string{}
		if cost.TokenCents == nil {
			parts = append(parts, "token_cents")
		}
		if cost.ToolCents == nil {
			parts = append(parts, "tool_cents")
		}
		if cost.CacheCents == nil {
			parts = append(parts, "cache_cents")
		}
		if len(parts) > 0 {
			missing = append(missing, domain.MissingCost{
				EventID: event.EventID, Period: event.Period,
				Reason: "missing_amount:" + joinComma(parts),
			})
		}
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].EventID < missing[j].EventID })
	return missing
}

func joinComma(parts []string) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += ","
		}
		out += part
	}
	return out
}

// CurrentVersion returns the latest saved snapshot version (0 if none).
func (s *Store) CurrentVersion() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.manifest.CurrentVersion
}
