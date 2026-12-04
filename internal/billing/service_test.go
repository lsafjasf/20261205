package billing

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testService(t *testing.T, rules []PriceRule) (*Service, *Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := OpenStore(path, rules)
	if err != nil {
		t.Fatal(err)
	}
	registry := defaultRegistry(t)
	service := NewService(store, registry)
	service.now = func() time.Time { return mustTime(t, "2026-12-05T12:00:00Z") }
	return service, store, path
}

func ruleFor(kind ToolKind, name, version, from string, prices map[CallResult]int64) PriceRule {
	return PriceRule{
		ToolKind:      kind,
		ToolName:      name,
		ToolVersion:   version,
		Currency:      DefaultCurrency,
		EffectiveFrom: mustParse(from),
		ResultPrices:  prices,
	}
}

func mustParse(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func standardRules() []PriceRule {
	return []PriceRule{
		ruleFor(ToolKindBuiltin, "summarize", "1.0.0", "2026-01-01T00:00:00Z", map[CallResult]int64{
			ResultSuccess: 120, ResultFailure: 0, ResultTimeout: 30, ResultRateLimited: 0,
		}),
		ruleFor(ToolKindExternal, "web_search", "2.0.0", "2026-01-01T00:00:00Z", map[CallResult]int64{
			ResultSuccess: 500, ResultFailure: 0, ResultTimeout: 100, ResultRateLimited: 0,
		}),
		ruleFor(ToolKindCompensation, "retry_call", "1.0.0", "2026-01-01T00:00:00Z", map[CallResult]int64{
			ResultSuccess: 50, ResultFailure: 0, ResultTimeout: 10, ResultRateLimited: 0,
		}),
	}
}

func record(t *testing.T, service *Service, requestID, scenario string) *CallRecord {
	t.Helper()
	record, err := service.RecordCall(context.Background(), RecordCallInput{
		AccountID:   "acct-1",
		RequestID:   requestID,
		ToolKind:    ToolKindBuiltin,
		ToolName:    "summarize",
		ToolVersion: "1.0.0",
		Scenario:    scenario,
		CalledAt:    mustParse("2026-12-05T10:00:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func TestSuccessCallChargesResultPrice(t *testing.T) {
	service, _, _ := testService(t, standardRules())
	result := record(t, service, "req-ok", "ok")
	if result.Call.Result != ResultSuccess {
		t.Fatalf("result = %q", result.Call.Result)
	}
	if result.Call.ToolVersion != "1.0.0" {
		t.Fatalf("version = %q", result.Call.ToolVersion)
	}
	if len(result.Charges) != 1 || result.Charges[0].AmountFen != 120 {
		t.Fatalf("charges = %+v", result.Charges)
	}
	if result.Reversal != nil {
		t.Fatalf("success must not be reversed: %+v", result.Reversal)
	}
	if result.NetFen != 120 {
		t.Fatalf("net = %d, want 120", result.NetFen)
	}
}

func TestFailureCallProducesReversalAndPersistsIt(t *testing.T) {
	service, _, path := testService(t, standardRules())
	result := record(t, service, "req-fail", "fail")
	if result.Reversal == nil {
		t.Fatal("failure should produce a reversal")
	}
	if result.Reversal.AmountFen != 120 {
		t.Fatalf("reversal amount = %d, want 120", result.Reversal.AmountFen)
	}
	if result.Reversal.Source.Type != SourceFailureReversal {
		t.Fatalf("reversal source = %q", result.Reversal.Source.Type)
	}
	if result.Reversal.Source.OriginalEntryID != result.Call.ProvisionalChargeID {
		t.Fatalf("reversal does not point at provisional charge: %+v", result.Reversal.Source)
	}
	if result.NetFen != 0 {
		t.Fatalf("net = %d, want 0 for failure price", result.NetFen)
	}
	if len(result.Charges) != 2 || result.Charges[1].Phase != ChargePhaseResult {
		t.Fatalf("result charge missing: %+v", result.Charges)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if len(state.PriceRules) == 0 || state.PriceRules[0].EffectiveFrom.IsZero() {
		t.Fatal("price effective periods were not written to JSON")
	}
	if len(state.Reversals) != 1 || state.Reversals[0].Source.Type != SourceFailureReversal {
		t.Fatalf("failure reversal was not written to JSON: %+v", state.Reversals)
	}
}

func TestTimeoutCallUsesTimeoutPriceAfterReversal(t *testing.T) {
	service, _, _ := testService(t, standardRules())
	result := record(t, service, "req-timeout", "timeout")
	if result.Call.Result != ResultTimeout {
		t.Fatalf("result = %q", result.Call.Result)
	}
	if result.NetFen != 30 {
		t.Fatalf("net = %d, want timeout price 30", result.NetFen)
	}
	if result.Charges[0].AmountFen+result.Charges[1].AmountFen-result.Reversal.AmountFen != 30 {
		t.Fatalf("unexpected ledger math: %+v", result)
	}
}

func TestZeroPricedFailureStillRecordsReversal(t *testing.T) {
	rules := []PriceRule{
		ruleFor(ToolKindBuiltin, "summarize", "1.0.0", "2026-01-01T00:00:00Z", map[CallResult]int64{
			ResultSuccess: 0, ResultFailure: 0, ResultTimeout: 0, ResultRateLimited: 0,
		}),
	}
	service, _, _ := testService(t, rules)
	result := record(t, service, "req-zero", "fail")
	if result.Reversal == nil {
		t.Fatal("failure reversal must be recorded even when the price is zero")
	}
	if result.Reversal.AmountFen != 0 || result.NetFen != 0 {
		t.Fatalf("reversal=%d net=%d", result.Reversal.AmountFen, result.NetFen)
	}
}

func TestDuplicateRequestIDIsIdempotent(t *testing.T) {
	service, _, _ := testService(t, standardRules())
	first := record(t, service, "req-idempotent", "ok")
	second := record(t, service, "req-idempotent", "ok")
	if !second.Replayed {
		t.Fatal("second call should be marked replayed")
	}
	if first.Call.ID != second.Call.ID {
		t.Fatalf("call id changed: %s vs %s", first.Call.ID, second.Call.ID)
	}
	bill, err := service.Bill(BillQuery{AccountID: "acct-1"})
	if err != nil {
		t.Fatal(err)
	}
	if bill.Calls != 1 || bill.NetFen != 120 {
		t.Fatalf("bill = calls %d net %d", bill.Calls, bill.NetFen)
	}
}

func TestManualAdjustmentRetainsSource(t *testing.T) {
	service, _, path := testService(t, standardRules())
	record(t, service, "req-adjust", "ok")
	adjustment, err := service.AddAdjustment(AdjustmentInput{
		AccountID:  "acct-1",
		AmountFen:  -50,
		Reason:     "customer dispute",
		Operator:   "ops-alice",
		Reference:  "ticket-123",
		OccurredAt: mustParse("2026-12-05T11:00:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if adjustment.Source.Type != SourceManualAdjustment || adjustment.Source.Operator != "ops-alice" {
		t.Fatalf("adjustment source = %+v", adjustment.Source)
	}
	bill, err := service.Bill(BillQuery{AccountID: "acct-1"})
	if err != nil {
		t.Fatal(err)
	}
	if bill.AdjustedFen != -50 || bill.NetFen != 70 {
		t.Fatalf("bill adjusted=%d net=%d", bill.AdjustedFen, bill.NetFen)
	}
	found := false
	for _, entry := range bill.Entries {
		if entry.Type == "adjustment" && entry.Source.Reference == "ticket-123" {
			found = true
		}
	}
	if !found {
		t.Fatal("adjustment provenance missing from bill entries")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Adjustments) != 1 || state.Adjustments[0].Source.Operator != "ops-alice" {
		t.Fatal("adjustment source was not persisted")
	}
}

func TestBillFiltersByToolVersionAndKind(t *testing.T) {
	service, _, _ := testService(t, standardRules())
	record(t, service, "req-builtin", "ok")
	if _, err := service.RecordCall(context.Background(), RecordCallInput{
		AccountID: "acct-1", RequestID: "req-external", ToolKind: ToolKindExternal,
		ToolName: "web_search", ToolVersion: "2.0.0", Scenario: "ok",
		CalledAt: mustParse("2026-12-05T10:30:00Z"),
	}); err != nil {
		t.Fatal(err)
	}
	bill, err := service.Bill(BillQuery{AccountID: "acct-1", ToolVersion: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if bill.Calls != 1 || len(bill.Lines) != 1 || bill.NetFen != 500 {
		t.Fatalf("version-filtered bill = %+v", bill)
	}
	if bill.Lines[0].ToolKind != ToolKindExternal {
		t.Fatalf("line kind = %q", bill.Lines[0].ToolKind)
	}
}

func TestFuturePriceChangeTakesEffectOnPeriod(t *testing.T) {
	service, _, _ := testService(t, standardRules())
	if _, err := service.AddPriceRule(PriceRule{
		ToolKind: ToolKindBuiltin, ToolName: "summarize", ToolVersion: "1.0.0",
		Currency:      DefaultCurrency,
		EffectiveFrom: mustParse("2027-01-01T00:00:00Z"),
		ResultPrices:  map[CallResult]int64{ResultSuccess: 80, ResultFailure: 0, ResultTimeout: 20},
	}); err != nil {
		t.Fatal(err)
	}
	before := record(t, service, "req-before", "ok")
	if before.AppliedResultPriceFen != 120 || before.NetFen != 120 {
		t.Fatalf("2026 price = %d net %d, want 120", before.AppliedResultPriceFen, before.NetFen)
	}
	after, err := service.RecordCall(context.Background(), RecordCallInput{
		AccountID: "acct-1", RequestID: "req-after", ToolKind: ToolKindBuiltin,
		ToolName: "summarize", ToolVersion: "1.0.0", Scenario: "ok",
		CalledAt: mustParse("2027-01-02T10:00:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if after.AppliedResultPriceFen != 80 || after.NetFen != 80 {
		t.Fatalf("2027 price = %d net %d, want 80", after.AppliedResultPriceFen, after.NetFen)
	}
}

func TestCompensationToolKindIsBilledSeparately(t *testing.T) {
	service, _, _ := testService(t, standardRules())
	result, err := service.RecordCall(context.Background(), RecordCallInput{
		AccountID: "acct-1", RequestID: "req-comp", ToolKind: ToolKindCompensation,
		ToolName: "retry_call", ToolVersion: "1.0.0", Scenario: "ok",
		CalledAt: mustParse("2026-12-05T10:00:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Call.ToolKind != ToolKindCompensation || result.NetFen != 50 {
		t.Fatalf("compensation = %+v", result)
	}
	bill, err := service.Bill(BillQuery{AccountID: "acct-1", ToolKind: ToolKindCompensation})
	if err != nil {
		t.Fatal(err)
	}
	if bill.Calls != 1 || bill.NetFen != 50 {
		t.Fatalf("compensation bill = %+v", bill)
	}
}

func TestRequestIDConflictIsRejected(t *testing.T) {
	service, _, _ := testService(t, standardRules())
	record(t, service, "req-conflict", "ok")
	_, err := service.RecordCall(context.Background(), RecordCallInput{
		AccountID: "acct-1", RequestID: "req-conflict", ToolKind: ToolKindExternal,
		ToolName: "web_search", ToolVersion: "2.0.0", Scenario: "ok",
	})
	if err == nil {
		t.Fatal("expected request ID conflict")
	}
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("conflict error = %v", err)
	}
}
