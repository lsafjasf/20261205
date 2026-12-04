package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"creditledger/internal/ledger"
)

type settlementCase struct {
	Key      string
	Outcome  ledger.Outcome
	Reserved int64
	Charge   int64
	Reason   string
}

func main() {
	dir := flag.String("dir", "data/demo", "Directory for demo JSON and audit output")
	flag.Parse()
	if err := runDemo(*dir); err != nil {
		fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
		os.Exit(1)
	}
}

func runDemo(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	auditLog, err := ledger.NewAuditLog(filepath.Join(dir, "audit.jsonl"))
	if err != nil {
		return err
	}
	store, err := ledger.New(ledger.WithAuditLog(auditLog))
	if err != nil {
		_ = auditLog.Close()
		return err
	}
	defer func() { _ = store.Close() }()

	router, err := ledger.NewDeliveryRouter(dir)
	if err != nil {
		return err
	}
	registry := ledger.NewDefaultPrincipalRegistry()
	finance := mustPrincipal(registry, "finance-admin")
	operator := mustPrincipal(registry, "settlement-operator")
	viewer := mustPrincipal(registry, "occupancy-viewer")

	if _, err := store.CreateAccount("acct-demo", 100_000, ledger.CurrencyCNY); err != nil {
		return err
	}

	cases := []settlementCase{
		{Key: "success", Outcome: ledger.OutcomeSuccess, Reserved: 10_000, Charge: 8_600, Reason: "请求成功，按实际用量结算"},
		{Key: "failed", Outcome: ledger.OutcomeFailed, Reserved: 5_000, Charge: 0, Reason: "下游执行失败，未产生费用"},
		{Key: "canceled", Outcome: ledger.OutcomeCanceled, Reserved: 4_000, Charge: 0, Reason: "任务在执行前取消"},
		{Key: "degraded", Outcome: ledger.OutcomeDegraded, Reserved: 8_000, Charge: 3_200, Reason: "主模型不可用，降级到标准模型"},
	}
	var successSettlement ledger.Settlement
	for index, item := range cases {
		reservation, err := store.Reserve(ledger.ReserveRequest{
			AccountID:      "acct-demo",
			Amount:         item.Reserved,
			Currency:       ledger.CurrencyCNY,
			Source:         ledger.Source{Type: "demo_request", ID: fmt.Sprintf("%s-request-%d", item.Key, index+1), Description: "演示请求来源"},
			RequestID:      fmt.Sprintf("req-%s", item.Key),
			TaskID:         fmt.Sprintf("task-%s", item.Key),
			IdempotencyKey: fmt.Sprintf("demo-reserve-%s", item.Key),
			TTL:            10 * time.Minute,
		})
		if err != nil {
			return err
		}
		charge := item.Charge
		settlement, err := store.Settle(ledger.SettleRequest{
			ReservationID:  reservation.ID,
			Outcome:        item.Outcome,
			ChargeAmount:   &charge,
			Reason:         item.Reason,
			ActorID:        finance.ID,
			IdempotencyKey: fmt.Sprintf("demo-settle-%s", item.Key),
		})
		if err != nil {
			return err
		}
		delivery, err := router.Deliver(finance, settlement)
		if err != nil {
			return err
		}
		printDelivery(item.Key, delivery)
		if item.Outcome == ledger.OutcomeSuccess {
			successSettlement = settlement
		}
	}

	expiredAt := time.Now().Add(-time.Minute)
	timeoutReservation, err := store.Reserve(ledger.ReserveRequest{
		AccountID:      "acct-demo",
		Amount:         3_000,
		Source:         ledger.Source{Type: "demo_task", ID: "task-timeout-demo", Description: "任务超时释放"},
		RequestID:      "req-timeout",
		TaskID:         "task-timeout-demo",
		IdempotencyKey: "demo-reserve-timeout",
		ExpiresAt:      &expiredAt,
	})
	if err != nil {
		return err
	}
	released, err := store.ReleaseExpired(time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("timeout release: reservation=%s released=%s audit_events=%d\n", timeoutReservation.ID, ledger.FormatAmount(timeoutReservation.Amount), len(store.ListAudit()))
	for _, item := range released {
		fmt.Printf("  - %s status=%s amount=%s\n", item.ID, item.Status, ledger.FormatAmount(item.ReleasedAmount))
	}

	accountID, limit, amount, requestCount := ledger.MockConcurrencyPlan()
	store.EnsureAccount(accountID, limit, ledger.CurrencyCNY)
	var waitGroup sync.WaitGroup
	accepted := make(chan ledger.Reservation, requestCount)
	rejected := make(chan error, requestCount)
	start := make(chan struct{})
	for index := int64(0); index < requestCount; index++ {
		waitGroup.Add(1)
		go func(index int64) {
			defer waitGroup.Done()
			<-start
			reservation, err := store.Reserve(ledger.ReserveRequest{
				AccountID:      accountID,
				Amount:         amount,
				Source:         ledger.Source{Type: "concurrent_request", ID: fmt.Sprintf("worker-%02d", index), Description: "并发压测来源"},
				RequestID:      fmt.Sprintf("conc-req-%02d", index),
				TaskID:         fmt.Sprintf("conc-task-%02d", index),
				IdempotencyKey: fmt.Sprintf("conc-reserve-%02d", index),
				TTL:            time.Hour,
			})
			if err != nil {
				rejected <- err
				return
			}
			accepted <- reservation
		}(index)
	}
	close(start)
	waitGroup.Wait()
	close(accepted)
	close(rejected)
	acceptedCount := len(accepted)
	rejectedCount := len(rejected)
	occupancy, err := store.Occupancy(accountID)
	if err != nil {
		return err
	}
	fmt.Printf("concurrency: requests=%d accepted=%d rejected=%d available=%s source_groups=%d\n", requestCount, acceptedCount, rejectedCount, ledger.FormatAmount(occupancy.Available), len(occupancy.SourceGroups))

	scenario, err := store.RunLateBillMock(finance.ID)
	if err != nil {
		return err
	}
	mockDelivery, err := router.Deliver(finance, scenario.Settlement)
	if err != nil {
		return err
	}
	fmt.Printf("late-bill mock: bills=%d replay_duplicate=%t replay_charged_status=%s delivery_written=%d\n",
		len(scenario.Bills), scenario.Replay.Duplicate, scenario.Replay.Bill.Status, len(mockDelivery.Delivered))

	viewerDelivery, err := router.Deliver(viewer, successSettlement)
	if err != nil {
		return err
	}
	fmt.Printf("permission demo: viewer success delivery skipped=%d reason=%s\n", len(viewerDelivery.Skipped), viewerDelivery.Skipped[0].Reason)

	permissionReservation, err := store.Reserve(ledger.ReserveRequest{
		AccountID:      "acct-demo",
		Amount:         1_000,
		Source:         ledger.Source{Type: "permission_demo", ID: "operator-failed"},
		RequestID:      "req-perm-failed",
		IdempotencyKey: "demo-perm-failed-reserve",
		TTL:            time.Hour,
	})
	if err != nil {
		return err
	}
	permissionSettlement, err := store.Settle(ledger.SettleRequest{
		ReservationID:  permissionReservation.ID,
		Outcome:        ledger.OutcomeFailed,
		Reason:         "操作员尝试投递失败结算",
		ActorID:        operator.ID,
		IdempotencyKey: "demo-perm-failed-settle",
	})
	if err != nil {
		return err
	}
	operatorDelivery, err := router.Deliver(operator, permissionSettlement)
	if err != nil {
		return err
	}
	financeDelivery, err := router.Deliver(finance, permissionSettlement)
	if err != nil {
		return err
	}
	fmt.Printf("permission routing: operator skipped=%d; finance written=%t duplicate=%t file_count=%d\n",
		len(operatorDelivery.Skipped), financeDelivery.Delivered[0].Written, financeDelivery.Delivered[0].Duplicate, financeDelivery.Delivered[0].RecordsInFile)

	allOccupancy, err := store.Occupancy("")
	if err != nil {
		return err
	}
	if err := writeJSONFile(filepath.Join(dir, "occupancy-snapshot.json"), allOccupancy); err != nil {
		return err
	}

	absoluteDir, _ := filepath.Abs(dir)
	fmt.Printf("output directory: %s\n", absoluteDir)
	for _, outcome := range []ledger.Outcome{ledger.OutcomeSuccess, ledger.OutcomeFailed, ledger.OutcomeCanceled, ledger.OutcomeDegraded} {
		path := router.FilePath(outcome)
		records := router.Records(outcome)
		fmt.Printf("  %-9s %s records=%d\n", outcome, path, len(records))
	}
	fmt.Printf("audit jsonl: %s events=%d\n", filepath.Join(absoluteDir, "audit.jsonl"), len(store.ListAudit()))
	fmt.Println("next: go run ./cmd/server --data-dir data/demo && open http://localhost:8080/occupancy")
	return nil
}

func mustPrincipal(registry *ledger.PrincipalRegistry, id string) ledger.Principal {
	principal, ok := registry.Get(id)
	if !ok {
		panic("missing principal: " + id)
	}
	return principal
}

func printDelivery(outcome string, delivery ledger.DeliveryResult) {
	if len(delivery.Delivered) > 0 {
		target := delivery.Delivered[0]
		fmt.Printf("settlement %-9s -> %s records=%d duplicate=%t\n", outcome, target.Path, target.RecordsInFile, target.Duplicate)
		return
	}
	if len(delivery.Skipped) > 0 {
		target := delivery.Skipped[0]
		fmt.Printf("settlement %-9s skipped: %s (%s)\n", outcome, target.Reason, target.Permission)
	}
}

func writeJSONFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
