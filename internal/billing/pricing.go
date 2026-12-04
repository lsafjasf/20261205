package billing

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var ErrNoPriceRule = errors.New("no price rule effective for this tool version and time")

// ValidationError marks caller-correctable input problems.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func invalidf(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

const DefaultCurrency = "CNY"

// NormalizePriceRule trims strings, applies defaults, and validates all
// invariants needed for deterministic period-based pricing.
func NormalizePriceRule(rule *PriceRule, now time.Time) error {
	rule.ID = strings.TrimSpace(rule.ID)
	rule.ToolName = strings.TrimSpace(rule.ToolName)
	rule.ToolVersion = strings.TrimSpace(rule.ToolVersion)
	rule.Currency = strings.ToUpper(strings.TrimSpace(rule.Currency))
	rule.Note = strings.TrimSpace(rule.Note)
	rule.EffectiveFrom = rule.EffectiveFrom.UTC()
	if rule.EffectiveTo != nil {
		to := rule.EffectiveTo.UTC()
		rule.EffectiveTo = &to
	}
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now.UTC()
	} else {
		rule.CreatedAt = rule.CreatedAt.UTC()
	}
	if rule.ID == "" {
		rule.ID = newID("pr")
	}
	if !rule.ToolKind.Valid() {
		return invalidf("tool_kind must be one of builtin, external, retry_compensation")
	}
	if rule.ToolName == "" {
		return invalidf("tool_name is required")
	}
	if rule.ToolVersion == "" {
		return invalidf("tool_version is required")
	}
	if rule.Currency == "" {
		rule.Currency = DefaultCurrency
	}
	if rule.Currency != DefaultCurrency {
		return invalidf("only %s is supported", DefaultCurrency)
	}
	if rule.EffectiveFrom.IsZero() {
		return invalidf("effective_from is required")
	}
	if rule.EffectiveTo != nil && !rule.EffectiveTo.After(rule.EffectiveFrom) {
		return invalidf("effective_to must be after effective_from")
	}
	if len(rule.ResultPrices) == 0 {
		return invalidf("result_prices_fen is required")
	}
	normalized := make(map[CallResult]int64, len(rule.ResultPrices))
	for result, price := range rule.ResultPrices {
		result = CallResult(strings.TrimSpace(string(result)))
		if !result.Valid() {
			return invalidf("unsupported call result %q", result)
		}
		if price < 0 {
			return invalidf("price for %s must not be negative", result)
		}
		normalized[result] = price
	}
	if _, ok := normalized[ResultSuccess]; !ok {
		return invalidf("result_prices_fen must include success")
	}
	rule.ResultPrices = normalized
	return nil
}

// AddPriceRule inserts a rule and closes any earlier open-ended rule at the
// new rule's effective start. It rejects ambiguous overlaps and refuses to
// place a rule inside or before an already-scheduled future period.
func AddPriceRule(state *State, rule PriceRule, now time.Time) (*PriceRule, error) {
	if err := NormalizePriceRule(&rule, now); err != nil {
		return nil, err
	}
	key := priceKey(rule.ToolKind, rule.ToolName, rule.ToolVersion)
	from := rule.EffectiveFrom
	to := rule.EffectiveTo

	for i := range state.PriceRules {
		existing := &state.PriceRules[i]
		if priceKey(existing.ToolKind, existing.ToolName, existing.ToolVersion) != key {
			continue
		}
		if existing.Currency != rule.Currency {
			return nil, invalidf("currency for %s must remain %s", key, existing.Currency)
		}
		if existing.EffectiveFrom.Equal(from) {
			return nil, invalidf("a price rule for %s already starts at %s", key, from.Format(time.RFC3339))
		}
		if existing.EffectiveFrom.After(from) {
			if to == nil || to.After(existing.EffectiveFrom) {
				return nil, invalidf("new rule overlaps scheduled rule %s for %s", existing.ID, key)
			}
			continue
		}
		// Existing rule starts before the new one. It may continue into the
		// new period only if the change starts exactly when it ends.
		if existing.EffectiveTo == nil || existing.EffectiveTo.After(from) {
			if existing.EffectiveTo == nil || !existing.EffectiveTo.Equal(from) {
				closedAt := from
				existing.EffectiveTo = &closedAt
				existing.Note = appendNote(existing.Note, "superseded by "+rule.ID)
			}
		}
	}

	state.PriceRules = append(state.PriceRules, rule)
	sortPriceRules(state.PriceRules)
	return &rule, nil
}

func appendNote(existing, addition string) string {
	if existing == "" {
		return addition
	}
	return existing + "; " + addition
}

func priceKey(kind ToolKind, name, version string) string {
	return string(kind) + "/" + name + "@" + version
}

func sortPriceRules(rules []PriceRule) {
	sort.SliceStable(rules, func(i, j int) bool {
		a, b := rules[i], rules[j]
		if a.ToolKind != b.ToolKind {
			return a.ToolKind < b.ToolKind
		}
		if a.ToolName != b.ToolName {
			return a.ToolName < b.ToolName
		}
		if a.ToolVersion != b.ToolVersion {
			return a.ToolVersion < b.ToolVersion
		}
		return a.EffectiveFrom.Before(b.EffectiveFrom)
	})
}

// ResolvePriceRule returns the single rule effective at the supplied instant.
func ResolvePriceRule(rules []PriceRule, kind ToolKind, name, version string, at time.Time) (*PriceRule, error) {
	var found *PriceRule
	for i := range rules {
		r := &rules[i]
		if r.ToolKind != kind || r.ToolName != name || r.ToolVersion != version {
			continue
		}
		if !r.EffectiveAt(at) {
			continue
		}
		if found == nil || r.EffectiveFrom.After(found.EffectiveFrom) {
			found = r
		}
	}
	if found == nil {
		return nil, fmt.Errorf("%w: %s at %s", ErrNoPriceRule, priceKey(kind, name, version), at.UTC().Format(time.RFC3339))
	}
	return found, nil
}

// ValidationErrors reports rules with overlapping windows for the same tool
// version, which would make price selection ambiguous.
func ValidatePriceRules(rules []PriceRule) error {
	for i := range rules {
		if err := NormalizePriceRule(&rules[i], rules[i].CreatedAt); err != nil {
			return err
		}
	}
	for i := 0; i < len(rules); i++ {
		for j := i + 1; j < len(rules); j++ {
			a, b := rules[i], rules[j]
			if priceKey(a.ToolKind, a.ToolName, a.ToolVersion) != priceKey(b.ToolKind, b.ToolName, b.ToolVersion) {
				continue
			}
			if a.EffectiveFrom.Equal(b.EffectiveFrom) {
				return invalidf("duplicate price rule start for %s", priceKey(a.ToolKind, a.ToolName, a.ToolVersion))
			}
			first, second := a, b
			if b.EffectiveFrom.Before(a.EffectiveFrom) {
				first, second = b, a
			}
			if first.EffectiveTo == nil || first.EffectiveTo.After(second.EffectiveFrom) {
				return invalidf("overlapping price rules for %s", priceKey(first.ToolKind, first.ToolName, first.ToolVersion))
			}
		}
	}
	return nil
}
