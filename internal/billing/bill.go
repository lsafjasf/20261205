package billing

import (
	"sort"
	"strings"
	"time"
)

const manualAdjustmentLineName = "manual_adjustment"

type BillQuery struct {
	AccountID   string
	From        time.Time
	To          time.Time
	ToolKind    ToolKind
	ToolVersion string
	Result      CallResult
}

type Bill struct {
	AccountID   string      `json:"account_id"`
	Currency    string      `json:"currency"`
	From        *time.Time  `json:"from,omitempty"`
	To          *time.Time  `json:"to,omitempty"`
	GeneratedAt time.Time   `json:"generated_at"`
	Calls       int         `json:"calls"`
	ChargedFen  int64       `json:"charged_fen"`
	ReversedFen int64       `json:"reversed_fen"`
	AdjustedFen int64       `json:"adjusted_fen"`
	NetFen      int64       `json:"net_fen"`
	Lines       []BillLine  `json:"lines"`
	Entries     []BillEntry `json:"entries"`
}

type BillLine struct {
	ToolKind    ToolKind   `json:"tool_kind,omitempty"`
	ToolName    string     `json:"tool_name"`
	ToolVersion string     `json:"tool_version,omitempty"`
	Result      CallResult `json:"result,omitempty"`
	Calls       int        `json:"calls"`
	ChargedFen  int64      `json:"charged_fen"`
	ReversedFen int64      `json:"reversed_fen"`
	AdjustedFen int64      `json:"adjusted_fen"`
	NetFen      int64      `json:"net_fen"`
}

type BillEntry struct {
	Type          string     `json:"type"`
	ID            string     `json:"id"`
	CallID        string     `json:"call_id,omitempty"`
	RequestID     string     `json:"request_id,omitempty"`
	ToolKind      ToolKind   `json:"tool_kind,omitempty"`
	ToolName      string     `json:"tool_name,omitempty"`
	ToolVersion   string     `json:"tool_version,omitempty"`
	Result        CallResult `json:"result,omitempty"`
	PriceRuleID   string     `json:"price_rule_id,omitempty"`
	PriceRuleFrom *time.Time `json:"price_rule_from,omitempty"`
	PriceRuleTo   *time.Time `json:"price_rule_to,omitempty"`
	AmountFen     int64      `json:"amount_fen"`
	OccurredAt    time.Time  `json:"occurred_at"`
	Reason        string     `json:"reason,omitempty"`
	Source        Source     `json:"source"`
}

func (s *Service) Bill(query BillQuery) (*Bill, error) {
	query.AccountID = strings.TrimSpace(query.AccountID)
	query.ToolVersion = strings.TrimSpace(query.ToolVersion)
	query.ToolKind = ToolKind(strings.TrimSpace(string(query.ToolKind)))
	query.Result = CallResult(strings.TrimSpace(string(query.Result)))
	if query.AccountID == "" {
		return nil, invalidf("account_id is required")
	}
	if !query.From.IsZero() {
		query.From = query.From.UTC()
	}
	if !query.To.IsZero() {
		query.To = query.To.UTC()
	}
	if !query.From.IsZero() && !query.To.IsZero() && query.To.Before(query.From) {
		return nil, invalidf("to must not be before from")
	}
	if query.ToolKind != "" && !query.ToolKind.Valid() {
		return nil, invalidf("invalid tool_kind filter")
	}
	if query.Result != "" && !query.Result.Valid() {
		return nil, invalidf("invalid result filter")
	}

	bill := &Bill{
		AccountID:   query.AccountID,
		Currency:    DefaultCurrency,
		GeneratedAt: s.now(),
		Lines:       make([]BillLine, 0),
		Entries:     make([]BillEntry, 0),
	}
	if !query.From.IsZero() {
		from := query.From
		bill.From = &from
	}
	if !query.To.IsZero() {
		to := query.To
		bill.To = &to
	}
	lines := make(map[string]*BillLine)

	err := s.store.View(func(state State) error {
		rules := make(map[string]PriceRule, len(state.PriceRules))
		for _, rule := range state.PriceRules {
			rules[rule.ID] = rule
		}
		chargesByID := make(map[string]Charge, len(state.Charges))
		for _, charge := range state.Charges {
			chargesByID[charge.ID] = charge
		}
		for _, call := range state.Calls {
			if !callMatches(call, query) {
				continue
			}
			line := billLine(lines, call.ToolKind, call.ToolName, call.ToolVersion, call.Result)
			line.Calls++
			bill.Calls++
		}
		for _, charge := range state.Charges {
			if !within(charge.CreatedAt, query.From, query.To) || !entryCallFieldsMatch(query,
				charge.ToolKind, charge.ToolName, charge.ToolVersion, charge.Result) || charge.AccountID != query.AccountID {
				continue
			}
			line := billLine(lines, charge.ToolKind, charge.ToolName, charge.ToolVersion, charge.Result)
			line.ChargedFen += charge.AmountFen
			line.NetFen += charge.AmountFen
			bill.ChargedFen += charge.AmountFen
			bill.NetFen += charge.AmountFen
			rule := rules[charge.PriceRuleID]
			bill.Entries = append(bill.Entries, BillEntry{
				Type:          "charge",
				ID:            charge.ID,
				CallID:        charge.CallID,
				RequestID:     charge.Source.RequestID,
				ToolKind:      charge.ToolKind,
				ToolName:      charge.ToolName,
				ToolVersion:   charge.ToolVersion,
				Result:        charge.Result,
				PriceRuleID:   charge.PriceRuleID,
				PriceRuleFrom: timePointer(rule.EffectiveFrom),
				PriceRuleTo:   rule.EffectiveTo,
				AmountFen:     charge.AmountFen,
				OccurredAt:    charge.CreatedAt,
				Source:        charge.Source,
				Reason:        charge.Phase,
			})
		}
		for _, reversal := range state.Reversals {
			if !within(reversal.CreatedAt, query.From, query.To) || !entryCallFieldsMatch(query,
				reversal.ToolKind, reversal.ToolName, reversal.ToolVersion, reversal.Result) || reversal.AccountID != query.AccountID {
				continue
			}
			line := billLine(lines, reversal.ToolKind, reversal.ToolName, reversal.ToolVersion, reversal.Result)
			line.ReversedFen += reversal.AmountFen
			line.NetFen -= reversal.AmountFen
			bill.ReversedFen += reversal.AmountFen
			bill.NetFen -= reversal.AmountFen
			entry := BillEntry{
				Type:        "reversal",
				ID:          reversal.ID,
				CallID:      reversal.CallID,
				RequestID:   reversal.Source.RequestID,
				ToolKind:    reversal.ToolKind,
				ToolName:    reversal.ToolName,
				ToolVersion: reversal.ToolVersion,
				Result:      reversal.Result,
				AmountFen:   -reversal.AmountFen,
				OccurredAt:  reversal.CreatedAt,
				Reason:      reversal.Reason,
				Source:      reversal.Source,
			}
			if original, ok := chargesByID[reversal.OriginalChargeID]; ok {
				entry.PriceRuleID = original.PriceRuleID
				rule := rules[original.PriceRuleID]
				entry.PriceRuleFrom = timePointer(rule.EffectiveFrom)
				entry.PriceRuleTo = rule.EffectiveTo
			}
			bill.Entries = append(bill.Entries, entry)
		}
		for _, adjustment := range state.Adjustments {
			if adjustment.AccountID != query.AccountID || !within(adjustment.CreatedAt, query.From, query.To) {
				continue
			}
			if !adjustmentMatches(adjustment, query) {
				continue
			}
			line := billLine(lines, "", manualAdjustmentLineName, adjustment.ToolVersion, "")
			line.AdjustedFen += adjustment.AmountFen
			line.NetFen += adjustment.AmountFen
			bill.AdjustedFen += adjustment.AmountFen
			bill.NetFen += adjustment.AmountFen
			bill.Entries = append(bill.Entries, BillEntry{
				Type:        "adjustment",
				ID:          adjustment.ID,
				ToolVersion: adjustment.ToolVersion,
				AmountFen:   adjustment.AmountFen,
				OccurredAt:  adjustment.CreatedAt,
				Reason:      adjustment.Reason,
				Source:      adjustment.Source,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		bill.Lines = append(bill.Lines, *line)
	}
	sortBillLines(bill.Lines)
	sortBillEntries(bill.Entries)
	return bill, nil
}

func timePointer(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	copy := value
	return &copy
}

func within(at, from, to time.Time) bool {
	if !from.IsZero() && at.Before(from) {
		return false
	}
	return to.IsZero() || at.Before(to)
}

func callMatches(call ToolCall, query BillQuery) bool {
	return call.AccountID == query.AccountID &&
		within(call.CalledAt, query.From, query.To) &&
		entryCallFieldsMatch(query, call.ToolKind, call.ToolName, call.ToolVersion, call.Result)
}

func entryCallFieldsMatch(query BillQuery, kind ToolKind, name, version string, result CallResult) bool {
	if query.ToolKind != "" && kind != query.ToolKind {
		return false
	}
	if query.ToolVersion != "" && version != query.ToolVersion {
		return false
	}
	if query.Result != "" && result != query.Result {
		return false
	}
	return true
}

func adjustmentMatches(adjustment Adjustment, query BillQuery) bool {
	if query.ToolKind != "" || query.Result != "" {
		return false
	}
	return query.ToolVersion == "" || adjustment.ToolVersion == query.ToolVersion
}

func billLine(lines map[string]*BillLine, kind ToolKind, name, version string, result CallResult) *BillLine {
	key := string(kind) + "\x00" + name + "\x00" + version + "\x00" + string(result)
	if line, ok := lines[key]; ok {
		return line
	}
	line := &BillLine{ToolKind: kind, ToolName: name, ToolVersion: version, Result: result}
	lines[key] = line
	return line
}

func sortBillLines(lines []BillLine) {
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if a.ToolKind != b.ToolKind {
			if a.ToolKind == "" {
				return false
			}
			if b.ToolKind == "" {
				return true
			}
			return a.ToolKind < b.ToolKind
		}
		if a.ToolName != b.ToolName {
			return a.ToolName < b.ToolName
		}
		if a.ToolVersion != b.ToolVersion {
			return a.ToolVersion < b.ToolVersion
		}
		return a.Result < b.Result
	})
}

func sortBillEntries(entries []BillEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].OccurredAt.Equal(entries[j].OccurredAt) {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].OccurredAt.Before(entries[j].OccurredAt)
	})
}
