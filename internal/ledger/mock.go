package ledger

import (
	"fmt"
	"time"
)

const MockLateBillAccountID = "acct-mock-late-bills"

func SampleLateBillRequests(accountID string, reservationID string, occurredAt time.Time) []LateBillRequest {
	mockSource := Source{
		Type:        "local_mock",
		ID:          "late-bill-sample",
		Description: "本地 mock 生成的迟到账单样例",
		Metadata:    map[string]any{"mock": true},
	}
	return []LateBillRequest{
		{
			ID:             "mock-bill-001",
			IdempotencyKey: "mock:late-bill:001",
			AccountID:      accountID,
			ReservationID:  reservationID,
			Amount:         1280,
			Currency:       CurrencyCNY,
			Reason:         "上游计量延迟补传：请求完成后的实际调用费用",
			Source:         mockSource,
			OccurredAt:     &occurredAt,
		},
		{
			ID:             "mock-bill-002",
			IdempotencyKey: "mock:late-bill:002",
			AccountID:      accountID,
			ReservationID:  reservationID,
			Amount:         360,
			Currency:       CurrencyCNY,
			Reason:         "上游计量延迟补传：降级路由差额",
			Source:         mockSource,
			OccurredAt:     &occurredAt,
		},
	}
}

type MockLateBillScenario struct {
	Account     Account          `json:"account"`
	Reservation Reservation      `json:"reservation"`
	Settlement  Settlement       `json:"settlement"`
	Bills       []LateBillResult `json:"bills"`
	Replay      LateBillResult   `json:"replay"`
}

func (l *Ledger) RunLateBillMock(actorID string) (*MockLateBillScenario, error) {
	account := l.EnsureAccount(MockLateBillAccountID, 1_000_000, CurrencyCNY)
	now := l.now()
	reservation, err := l.Reserve(ReserveRequest{
		AccountID: account.ID,
		Amount:    10_000,
		Currency:  CurrencyCNY,
		Source:    Source{Type: "local_mock", ID: "mock-reservation", Description: "迟到账单 Mock 的原始请求"},
		RequestID: "mock-request-late-bill",
		TaskID:    "mock-task-late-bill",
		TTL:       time.Hour,
	})
	if err != nil {
		return nil, err
	}
	charge := int64(9_200)
	settlement, err := l.Settle(SettleRequest{
		ReservationID: reservation.ID,
		Outcome:       OutcomeSuccess,
		ChargeAmount:  &charge,
		Reason:        "mock 请求成功，按实际用量结算",
		ActorID:       actorID,
	})
	if err != nil {
		return nil, err
	}

	requests := SampleLateBillRequests(account.ID, reservation.ID, now.Add(2*time.Minute))
	batchID := l.newID("mock-batch")
	for index := range requests {
		requests[index].ID = fmt.Sprintf("%s-bill-%03d", batchID, index+1)
		requests[index].IdempotencyKey = fmt.Sprintf("mock:late-bill:%s:%03d", batchID, index+1)
		requests[index].Source.ID = fmt.Sprintf("late-bill-sample:%s", batchID)
	}
	results := make([]LateBillResult, 0, len(requests))
	for _, request := range requests {
		result, err := l.AppendLateBill(request)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	replay, err := l.AppendLateBill(requests[0])
	if err != nil {
		return nil, err
	}
	return &MockLateBillScenario{
		Account:     account,
		Reservation: reservation,
		Settlement:  settlement,
		Bills:       results,
		Replay:      replay,
	}, nil
}

func MockConcurrencyPlan() (accountID string, creditLimit, reservationAmount, requestCount int64) {
	return "acct-concurrency-demo", 10_000, 1_000, 32
}

func FormatAmount(amount int64) string {
	negative := amount < 0
	if negative {
		amount = -amount
	}
	whole := amount / 100
	fraction := amount % 100
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, whole, fraction)
}
