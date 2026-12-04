package engine

import (
	"fmt"
	"sort"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

// ErrMissingCost means aggregation was attempted before every event had a
// complete cost record (real or marked mock estimate). The missing event ids
// are returned so the service can fill them instead of assuming zero.
type ErrMissingCost struct {
	EventIDs []string
}

func (e ErrMissingCost) Error() string {
	return fmt.Sprintf("missing cost records for %v; costs must not be assumed zero", e.EventIDs)
}

// Result is a fully aggregated, traceable unit-economics result set.
type Result struct {
	Rows           []domain.GroupRow
	Total          domain.GroupRow
	EstimatedCount int
}

// Aggregate groups events by tenant/function/model/cache state and computes
// revenue, token/tool/cache cost and gross profit. It fails loudly on missing
// costs and on zero amounts lacking registered vouchers.
func Aggregate(
	events []domain.UsageEvent,
	costs map[string]domain.CostRecord,
	vouchers map[string]domain.Voucher,
) (Result, error) {
	groups := map[domain.GroupKey]*domain.GroupRow{}
	var order []domain.GroupKey
	missing := []string{}
	estimatedEvents := map[string]bool{}

	for _, event := range events {
		cost, ok := costs[event.EventID]
		if !ok || cost.TokenCents == nil || cost.ToolCents == nil || cost.CacheCents == nil {
			missing = append(missing, event.EventID)
			continue
		}
		if err := validateVouchers(cost, vouchers); err != nil {
			return Result{}, err
		}
		if cost.Estimated {
			estimatedEvents[event.EventID] = true
		}

		key := domain.GroupKey{
			TenantID: event.TenantID, FunctionID: event.FunctionID,
			ModelID: event.ModelID, CacheState: event.CacheState,
		}
		row, exists := groups[key]
		if !exists {
			row = &domain.GroupRow{GroupKey: key, Period: event.Period, EventIDs: []string{}}
			groups[key] = row
			order = append(order, key)
		}
		row.Events++
		row.InputTokens += event.InputTokens
		row.OutputTokens += event.OutputTokens
		row.ToolCalls += event.ToolCalls
		row.RevenueCents += event.RevenueCents
		row.TokenCostCents += *cost.TokenCents
		row.ToolCostCents += *cost.ToolCents
		row.CacheCostCents += *cost.CacheCents
		if cost.Estimated {
			row.EstimatedEvents++
		}
		row.EventIDs = append(row.EventIDs, event.EventID)
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		return Result{}, ErrMissingCost{EventIDs: missing}
	}

	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.TenantID != b.TenantID {
			return a.TenantID < b.TenantID
		}
		if a.FunctionID != b.FunctionID {
			return a.FunctionID < b.FunctionID
		}
		if a.ModelID != b.ModelID {
			return a.ModelID < b.ModelID
		}
		return a.CacheState < b.CacheState
	})

	result := Result{Rows: make([]domain.GroupRow, 0, len(order)), EstimatedCount: len(estimatedEvents)}
	total := domain.GroupRow{EventIDs: []string{}}
	for _, key := range order {
		row := groups[key]
		row.GrossProfitCents = row.RevenueCents - row.TokenCostCents - row.ToolCostCents - row.CacheCostCents
		sort.Strings(row.EventIDs)
		result.Rows = append(result.Rows, *row)

		total.Events += row.Events
		total.InputTokens += row.InputTokens
		total.OutputTokens += row.OutputTokens
		total.ToolCalls += row.ToolCalls
		total.RevenueCents += row.RevenueCents
		total.TokenCostCents += row.TokenCostCents
		total.ToolCostCents += row.ToolCostCents
		total.CacheCostCents += row.CacheCostCents
		total.GrossProfitCents += row.GrossProfitCents
		total.EstimatedEvents += row.EstimatedEvents
		total.EventIDs = append(total.EventIDs, row.EventIDs...)
	}
	result.Total = total
	return result, nil
}

func validateVouchers(cost domain.CostRecord, vouchers map[string]domain.Voucher) error {
	zeroLine := false
	if (cost.TokenCents != nil && *cost.TokenCents == 0) ||
		(cost.ToolCents != nil && *cost.ToolCents == 0) ||
		(cost.CacheCents != nil && *cost.CacheCents == 0) {
		zeroLine = true
	}
	if !zeroLine {
		return nil
	}
	if len(cost.VoucherIDs) == 0 {
		return fmt.Errorf("zero cost for event %s has no voucher", cost.EventID)
	}
	for _, id := range cost.VoucherIDs {
		if _, ok := vouchers[id]; !ok {
			return fmt.Errorf("zero cost for event %s references unknown voucher %s", cost.EventID, id)
		}
	}
	return nil
}
