package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLateBillCanAppendButCannotDuplicateCharge(t *testing.T) {
	store, _ := newTestLedger(t)
	if _, err := store.CreateAccount("acct", 100_000, CurrencyCNY); err != nil {
		t.Fatalf("create account: %v", err)
	}
	reservation := reserveForTest(t, store, "acct", 10_000, "late-bill-reservation")
	request := LateBillRequest{
		IdempotencyKey: "late-bill-key-1",
		AccountID:      "acct",
		ReservationID:  reservation.ID,
		Amount:         1_280,
		Reason:         "delayed metering",
		Source:         Source{Type: "local_mock", ID: "sample-001"},
	}
	first, err := store.AppendLateBill(request)
	if err != nil {
		t.Fatalf("append late bill: %v", err)
	}
	if first.Duplicate || first.Bill.Status != BillCharged || first.Bill.ChargedAt == nil {
		t.Fatalf("unexpected first bill result: %+v", first)
	}

	second, err := store.AppendLateBill(request)
	if err != nil {
		t.Fatalf("replay late bill: %v", err)
	}
	if !second.Duplicate || second.Bill.ID != first.Bill.ID {
		t.Fatalf("duplicate replay result=%+v first=%+v", second, first)
	}
	bills := store.ListLateBills("acct")
	if len(bills) != 1 {
		t.Fatalf("late bills count = %d, want 1", len(bills))
	}
	account, _ := store.GetAccount("acct")
	if account.Charged != 1_280 {
		t.Fatalf("charged = %d, duplicate late bill was charged again", account.Charged)
	}

	duplicateAudit := false
	for _, event := range store.ListAudit() {
		if event.Type == "late_bill.duplicate_ignored" && event.BillID == first.Bill.ID {
			duplicateAudit = true
		}
	}
	if !duplicateAudit {
		t.Fatal("duplicate late bill audit missing")
	}

	if _, err := store.CreateAccount("poor", 100, CurrencyCNY); err != nil {
		t.Fatalf("create poor account: %v", err)
	}
	reserveForTest(t, store, "poor", 60, "poor-reservation")
	pendingRequest := LateBillRequest{
		IdempotencyKey: "late-bill-pending",
		AccountID:      "poor",
		Amount:         50,
		Source:         Source{Type: "local_mock", ID: "sample-pending"},
	}
	pending, err := store.AppendLateBill(pendingRequest)
	if err != nil {
		t.Fatalf("append pending late bill: %v", err)
	}
	if pending.Bill.Status != BillPending {
		t.Fatalf("bill status = %s, want pending", pending.Bill.Status)
	}
	pendingReplay, err := store.AppendLateBill(pendingRequest)
	if err != nil {
		t.Fatalf("replay pending bill: %v", err)
	}
	if !pendingReplay.Duplicate || pendingReplay.Bill.ID != pending.Bill.ID {
		t.Fatalf("pending replay not idempotent: %+v", pendingReplay)
	}
	poorAccount, _ := store.GetAccount("poor")
	if poorAccount.Charged != 0 {
		t.Fatalf("pending bill charged %d before quota became available", poorAccount.Charged)
	}
	if len(store.ListLateBills("poor")) != 1 {
		t.Fatal("pending late bill was not appended exactly once")
	}
}

func TestDeliveryRoutesSettlementsByCurrentPermissions(t *testing.T) {
	store, dir := newTestLedger(t)
	router, err := NewDeliveryRouter(dir)
	if err != nil {
		t.Fatalf("create delivery router: %v", err)
	}
	registry := NewDefaultPrincipalRegistry()
	finance, _ := registry.Get("finance-admin")
	operator, _ := registry.Get("settlement-operator")
	viewer, _ := registry.Get("occupancy-viewer")
	if _, err := store.CreateAccount("acct", 100_000, CurrencyCNY); err != nil {
		t.Fatalf("create account: %v", err)
	}

	outcomes := []Outcome{OutcomeSuccess, OutcomeFailed, OutcomeCanceled, OutcomeDegraded}
	for _, outcome := range outcomes {
		reservation := reserveForTest(t, store, "acct", 1_000, "delivery-"+string(outcome))
		charge := int64(0)
		if outcome == OutcomeSuccess {
			charge = 900
		} else if outcome == OutcomeDegraded {
			charge = 400
		}
		settlement, err := store.Settle(SettleRequest{
			ReservationID:  reservation.ID,
			Outcome:        outcome,
			ChargeAmount:   &charge,
			ActorID:        finance.ID,
			IdempotencyKey: "delivery-settle-" + string(outcome),
		})
		if err != nil {
			t.Fatalf("settle %s: %v", outcome, err)
		}
		delivery, err := router.Deliver(finance, settlement)
		if err != nil {
			t.Fatalf("deliver %s: %v", outcome, err)
		}
		if len(delivery.Delivered) != 1 || !delivery.Delivered[0].Written {
			t.Fatalf("finance delivery for %s failed: %+v", outcome, delivery)
		}
	}

	failedRecords := router.Records(OutcomeFailed)
	if len(failedRecords) != 1 {
		t.Fatalf("failed records = %d, want 1", len(failedRecords))
	}
	operatorFailed, err := router.Deliver(operator, failedRecords[0])
	if err != nil {
		t.Fatalf("operator failed delivery: %v", err)
	}
	if len(operatorFailed.Skipped) != 1 || operatorFailed.Skipped[0].Reason != "permission_denied" {
		t.Fatalf("operator should be denied failed file: %+v", operatorFailed)
	}
	if len(router.Records(OutcomeFailed)) != 1 {
		t.Fatal("denied delivery modified failed JSON file")
	}

	successRecords := router.Records(OutcomeSuccess)
	viewerDelivery, err := router.Deliver(viewer, successRecords[0])
	if err != nil {
		t.Fatalf("viewer delivery: %v", err)
	}
	if len(viewerDelivery.Skipped) != 1 {
		t.Fatalf("viewer should not receive settlement files: %+v", viewerDelivery)
	}

	redelivery, err := router.Deliver(finance, successRecords[0])
	if err != nil {
		t.Fatalf("redeliver success: %v", err)
	}
	if len(redelivery.Delivered) != 1 || !redelivery.Delivered[0].Duplicate || redelivery.Delivered[0].RecordsInFile != 1 {
		t.Fatalf("redelivery should deduplicate record: %+v", redelivery)
	}

	degradedReservation := reserveForTest(t, store, "acct", 1_000, "operator-degraded")
	degradedCharge := int64(500)
	degradedSettlement, err := store.Settle(SettleRequest{
		ReservationID: degradedReservation.ID,
		Outcome:       OutcomeDegraded,
		ChargeAmount:  &degradedCharge,
		ActorID:       operator.ID,
	})
	if err != nil {
		t.Fatalf("operator degraded settlement: %v", err)
	}
	operatorDegraded, err := router.Deliver(operator, degradedSettlement)
	if err != nil {
		t.Fatalf("operator degraded delivery: %v", err)
	}
	if len(operatorDegraded.Delivered) != 1 || operatorDegraded.Delivered[0].Duplicate {
		t.Fatalf("operator should append new degraded record: %+v", operatorDegraded)
	}

	for _, outcome := range outcomes {
		path := router.FilePath(outcome)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var records []Settlement
		if err := json.Unmarshal(data, &records); err != nil {
			t.Fatalf("parse %s JSON array: %v", path, err)
		}
		for _, record := range records {
			if record.Outcome != outcome {
				t.Fatalf("file %s contains outcome %s", filepath.Base(path), record.Outcome)
			}
		}
	}
	if len(router.Records(OutcomeDegraded)) != 2 {
		t.Fatalf("degraded file records = %d, want 2", len(router.Records(OutcomeDegraded)))
	}
}

func TestLateBillMockScenarioReplaysWithoutDuplicateCharge(t *testing.T) {
	store, _ := newTestLedger(t)
	scenario, err := store.RunLateBillMock("finance-admin")
	if err != nil {
		t.Fatalf("run mock scenario: %v", err)
	}
	if len(scenario.Bills) != 2 {
		t.Fatalf("mock bills = %d, want 2 samples", len(scenario.Bills))
	}
	if !scenario.Replay.Duplicate {
		t.Fatal("mock replay should be marked duplicate")
	}
	account, err := store.GetAccount(MockLateBillAccountID)
	if err != nil {
		t.Fatalf("get mock account: %v", err)
	}
	expectedCharged := scenario.Settlement.ChargedAmount + 1_280 + 360
	if account.Charged != expectedCharged {
		t.Fatalf("mock account charged = %d, want %d", account.Charged, expectedCharged)
	}
	if len(store.ListLateBills(MockLateBillAccountID)) != 2 {
		t.Fatal("mock duplicate replay created an extra bill")
	}
}
