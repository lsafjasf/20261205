package billing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Service struct {
	store *Store
	mock  MockClient
	now   func() time.Time
	mu    sync.Mutex
}

func NewService(store *Store, mock MockClient) *Service {
	return &Service{
		store: store,
		mock:  mock,
		now:   func() time.Time { return time.Now().UTC() },
	}
}

type RecordCallInput struct {
	AccountID   string    `json:"account_id"`
	RequestID   string    `json:"request_id,omitempty"`
	ToolKind    ToolKind  `json:"tool_kind"`
	ToolName    string    `json:"tool_name"`
	ToolVersion string    `json:"tool_version,omitempty"`
	Scenario    string    `json:"scenario,omitempty"`
	CalledAt    time.Time `json:"called_at,omitempty"`
}

type CallRecord struct {
	Call                  ToolCall  `json:"call"`
	PriceRule             PriceRule `json:"price_rule"`
	Charges               []Charge  `json:"charges"`
	Reversal              *Reversal `json:"reversal,omitempty"`
	AppliedResultPriceFen int64     `json:"applied_result_price_fen"`
	NetFen                int64     `json:"net_fen"`
	Replayed              bool      `json:"replayed,omitempty"`
}

func (s *Service) RecordCall(ctx context.Context, input RecordCallInput) (*CallRecord, error) {
	if s.mock == nil {
		return nil, fmt.Errorf("mock client is required")
	}
	input.AccountID = strings.TrimSpace(input.AccountID)
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.ToolName = strings.TrimSpace(input.ToolName)
	input.ToolVersion = strings.TrimSpace(input.ToolVersion)
	input.ToolKind = ToolKind(strings.TrimSpace(string(input.ToolKind)))
	input.Scenario = strings.TrimSpace(input.Scenario)
	if input.AccountID == "" {
		return nil, invalidf("account_id is required")
	}
	if !input.ToolKind.Valid() {
		return nil, invalidf("tool_kind must be one of builtin, external, retry_compensation")
	}
	if input.ToolName == "" {
		return nil, invalidf("tool_name is required")
	}
	if input.CalledAt.IsZero() {
		input.CalledAt = s.now().UTC()
	} else {
		input.CalledAt = input.CalledAt.UTC()
	}

	existing, err := s.findReplay(input)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	mockResponse, err := s.mock.Invoke(ctx, MockRequest{
		AccountID:   input.AccountID,
		ToolKind:    input.ToolKind,
		ToolName:    input.ToolName,
		ToolVersion: input.ToolVersion,
		Scenario:    input.Scenario,
	})
	if err != nil {
		return nil, err
	}
	if mockResponse.ToolVersion == "" || !mockResponse.Result.Valid() {
		return nil, fmt.Errorf("local mock returned an incomplete response: %+v", mockResponse)
	}
	if mockResponse.ToolKind != input.ToolKind || mockResponse.ToolName != input.ToolName {
		return nil, fmt.Errorf("local mock returned tool %s/%s, wanted %s/%s",
			mockResponse.ToolKind, mockResponse.ToolName, input.ToolKind, input.ToolName)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var record *CallRecord
	err = s.store.Update(func(state *State) error {
		existing, err := buildReplay(state, input)
		if err != nil {
			return err
		}
		if existing != nil {
			record = existing
			return nil
		}
		rule, err := ResolvePriceRule(state.PriceRules, input.ToolKind, input.ToolName, mockResponse.ToolVersion, input.CalledAt)
		if err != nil {
			return err
		}
		callID := newID("call")
		provisional := Charge{
			ID:          newID("chg"),
			AccountID:   input.AccountID,
			CallID:      callID,
			ToolKind:    input.ToolKind,
			ToolName:    input.ToolName,
			ToolVersion: mockResponse.ToolVersion,
			Result:      mockResponse.Result,
			PriceRuleID: rule.ID,
			Currency:    rule.Currency,
			AmountFen:   rule.PriceFor(ResultSuccess),
			Phase:       ChargePhaseProvisional,
			CreatedAt:   input.CalledAt,
			Source: Source{
				Type:        SourceToolCall,
				CallID:      callID,
				RequestID:   input.RequestID,
				ToolVersion: mockResponse.ToolVersion,
				Result:      mockResponse.Result,
			},
		}
		call := ToolCall{
			ID:                  callID,
			AccountID:           input.AccountID,
			RequestID:           input.RequestID,
			ToolKind:            input.ToolKind,
			ToolName:            input.ToolName,
			ToolVersion:         mockResponse.ToolVersion,
			Scenario:            mockResponse.Scenario,
			Result:              mockResponse.Result,
			MockMessage:         mockResponse.Message,
			CalledAt:            input.CalledAt,
			PriceRuleID:         rule.ID,
			Currency:            rule.Currency,
			ProvisionalChargeID: provisional.ID,
			FinalChargeID:       provisional.ID,
		}
		state.Calls = append(state.Calls, call)
		state.Charges = append(state.Charges, provisional)

		charges := []Charge{provisional}
		var reversal *Reversal
		if mockResponse.Result != ResultSuccess {
			// The provisional success charge is reversed because the call did
			// not succeed; the final charge reflects the actual result price.
			rev := Reversal{
				ID:               newID("rev"),
				AccountID:        input.AccountID,
				CallID:           callID,
				OriginalChargeID: provisional.ID,
				ToolKind:         input.ToolKind,
				ToolName:         input.ToolName,
				ToolVersion:      mockResponse.ToolVersion,
				Result:           mockResponse.Result,
				Currency:         rule.Currency,
				AmountFen:        provisional.AmountFen,
				Reason:           "automatic failure reversal: result=" + string(mockResponse.Result),
				CreatedAt:        input.CalledAt,
				Source: Source{
					Type:            SourceFailureReversal,
					CallID:          callID,
					RequestID:       input.RequestID,
					OriginalEntryID: provisional.ID,
					ToolVersion:     mockResponse.ToolVersion,
					Result:          mockResponse.Result,
					Reason:          "result=" + string(mockResponse.Result),
				},
			}
			state.Reversals = append(state.Reversals, rev)
			call.ReversalID = rev.ID
			reversal = &rev
			state.Calls[len(state.Calls)-1] = call
			final := Charge{
				ID:          newID("chg"),
				AccountID:   input.AccountID,
				CallID:      callID,
				ToolKind:    input.ToolKind,
				ToolName:    input.ToolName,
				ToolVersion: mockResponse.ToolVersion,
				Result:      mockResponse.Result,
				PriceRuleID: rule.ID,
				Currency:    rule.Currency,
				AmountFen:   rule.PriceFor(mockResponse.Result),
				Phase:       ChargePhaseResult,
				CreatedAt:   input.CalledAt,
				Source: Source{
					Type:        SourceToolCall,
					CallID:      callID,
					RequestID:   input.RequestID,
					ToolVersion: mockResponse.ToolVersion,
					Result:      mockResponse.Result,
				},
			}
			state.Charges = append(state.Charges, final)
			charges = append(charges, final)
			call.FinalChargeID = final.ID
			state.Calls[len(state.Calls)-1] = call
		}

		var net int64
		for _, charge := range charges {
			net += charge.AmountFen
		}
		if reversal != nil {
			net -= reversal.AmountFen
		}
		record = &CallRecord{
			Call:                  call,
			PriceRule:             *rule,
			Charges:               charges,
			Reversal:              reversal,
			AppliedResultPriceFen: rule.PriceFor(mockResponse.Result),
			NetFen:                net,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	record.PriceRule = clonePriceRule(record.PriceRule)
	return record, nil
}

func (s *Service) findReplay(input RecordCallInput) (*CallRecord, error) {
	if input.RequestID == "" {
		return nil, nil
	}
	var record *CallRecord
	err := s.store.View(func(state State) error {
		var err error
		record, err = buildReplay(&state, input)
		return err
	})
	return record, err
}

func buildReplay(state *State, input RecordCallInput) (*CallRecord, error) {
	if input.RequestID == "" {
		return nil, nil
	}
	for i := range state.Calls {
		call := state.Calls[i]
		if call.AccountID != input.AccountID || call.RequestID != input.RequestID {
			continue
		}
		if call.ToolKind != input.ToolKind || call.ToolName != input.ToolName {
			return nil, invalidf("request_id %s was already used for %s/%s",
				input.RequestID, call.ToolKind, call.ToolName)
		}
		if input.ToolVersion != "" && call.ToolVersion != input.ToolVersion {
			return nil, invalidf("request_id %s was already used for version %s", input.RequestID, call.ToolVersion)
		}
		if input.Scenario != "" && call.Scenario != input.Scenario {
			return nil, invalidf("request_id %s was already used for scenario %s", input.RequestID, call.Scenario)
		}
		return recordFromState(*state, call, true), nil
	}
	return nil, nil
}

func recordFromState(state State, call ToolCall, replayed bool) *CallRecord {
	record := &CallRecord{Call: call, Replayed: replayed}
	for i := range state.PriceRules {
		if state.PriceRules[i].ID == call.PriceRuleID {
			record.PriceRule = clonePriceRule(state.PriceRules[i])
			break
		}
	}
	record.AppliedResultPriceFen = record.PriceRule.PriceFor(call.Result)
	for i := range state.Charges {
		charge := state.Charges[i]
		if charge.CallID != call.ID {
			continue
		}
		record.Charges = append(record.Charges, charge)
		record.NetFen += charge.AmountFen
	}
	for i := range state.Reversals {
		reversal := state.Reversals[i]
		if reversal.CallID != call.ID {
			continue
		}
		rev := reversal
		record.Reversal = &rev
		record.NetFen -= reversal.AmountFen
	}
	return record
}

func clonePriceRule(rule PriceRule) PriceRule {
	clone := rule
	if rule.EffectiveTo != nil {
		to := *rule.EffectiveTo
		clone.EffectiveTo = &to
	}
	if rule.ResultPrices != nil {
		clone.ResultPrices = make(map[CallResult]int64, len(rule.ResultPrices))
		for result, price := range rule.ResultPrices {
			clone.ResultPrices[result] = price
		}
	}
	return clone
}

type AdjustmentInput struct {
	AccountID   string    `json:"account_id"`
	AmountFen   int64     `json:"amount_fen"`
	Currency    string    `json:"currency,omitempty"`
	ToolVersion string    `json:"tool_version,omitempty"`
	Reason      string    `json:"reason"`
	Operator    string    `json:"operator"`
	Reference   string    `json:"reference,omitempty"`
	OccurredAt  time.Time `json:"occurred_at,omitempty"`
}

func (s *Service) AddAdjustment(input AdjustmentInput) (*Adjustment, error) {
	input.AccountID = strings.TrimSpace(input.AccountID)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.ToolVersion = strings.TrimSpace(input.ToolVersion)
	input.Reason = strings.TrimSpace(input.Reason)
	input.Operator = strings.TrimSpace(input.Operator)
	input.Reference = strings.TrimSpace(input.Reference)
	if input.AccountID == "" {
		return nil, invalidf("account_id is required")
	}
	if input.AmountFen == 0 {
		return nil, invalidf("amount_fen must not be zero")
	}
	if input.Currency == "" {
		input.Currency = DefaultCurrency
	}
	if input.Currency != DefaultCurrency {
		return nil, invalidf("only %s is supported", DefaultCurrency)
	}
	if input.Reason == "" {
		return nil, invalidf("reason is required")
	}
	if input.Operator == "" {
		return nil, invalidf("operator is required")
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = s.now().UTC()
	} else {
		input.OccurredAt = input.OccurredAt.UTC()
	}
	adjustment := Adjustment{
		ID:          newID("adj"),
		AccountID:   input.AccountID,
		AmountFen:   input.AmountFen,
		Currency:    input.Currency,
		ToolVersion: input.ToolVersion,
		Reason:      input.Reason,
		Operator:    input.Operator,
		Reference:   input.Reference,
		CreatedAt:   input.OccurredAt,
		Source: Source{
			Type:        SourceManualAdjustment,
			ToolVersion: input.ToolVersion,
			Operator:    input.Operator,
			Reason:      input.Reason,
			Reference:   input.Reference,
		},
	}
	if err := s.store.Update(func(state *State) error {
		state.Adjustments = append(state.Adjustments, adjustment)
		return nil
	}); err != nil {
		return nil, err
	}
	return &adjustment, nil
}

func (s *Service) AddPriceRule(rule PriceRule) (*PriceRule, error) {
	var created *PriceRule
	err := s.store.Update(func(state *State) error {
		var err error
		created, err = AddPriceRule(state, rule, s.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	clone := clonePriceRule(*created)
	return &clone, nil
}

func (s *Service) ListPriceRules() ([]PriceRule, error) {
	var rules []PriceRule
	err := s.store.View(func(state State) error {
		rules = make([]PriceRule, len(state.PriceRules))
		for i, rule := range state.PriceRules {
			rules[i] = clonePriceRule(rule)
		}
		return nil
	})
	return rules, err
}

func (s *Service) ListCalls(accountID string, limit int) ([]ToolCall, error) {
	var calls []ToolCall
	err := s.store.View(func(state State) error {
		for _, call := range state.Calls {
			if accountID != "" && call.AccountID != accountID {
				continue
			}
			calls = append(calls, call)
		}
		sortCallsDescending(calls)
		if limit > 0 && len(calls) > limit {
			calls = calls[:limit]
		}
		return nil
	})
	return calls, err
}

func isValidationError(err error) bool {
	var validation *ValidationError
	return errors.As(err, &validation)
}
