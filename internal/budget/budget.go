// Package budget maintains the rolling-window error-budget ledger.
//
// Every observed request is tagged with one of four failure categories
// (retry / timeout / schema / cancel). The ledger is concurrency safe and
// keeps a 10 minute sliding window in process memory; the manual override
// expiry is persisted separately as JSON by the circuit package.
package budget

import (
	"sync"
	"time"
)

const (
	// WindowSeconds is the rolling observation window exposed to the UI.
	WindowSeconds = 600
	// Window is the same window as a duration.
	Window = 10 * time.Minute
	// SLOTarget is the availability target (99%).
	SLOTarget = 0.99
	// RecentLimit is the number of newest events returned in the feed.
	RecentLimit = 15
)

// Category is the coarse failure taxonomy required by the task.
type Category string

const (
	CategoryRetry   Category = "retry"
	CategoryTimeout Category = "timeout"
	CategorySchema  Category = "schema"
	CategoryCancel  Category = "cancel"
)

// EventKind distinguishes terminal requests from retry attempts and rejects.
type EventKind string

const (
	KindTerminal      EventKind = "terminal"
	KindRetryAttempt  EventKind = "retry_attempt"
	KindCircuitReject EventKind = "circuit_reject"
	KindSystem        EventKind = "system"
)

// Event is one immutable ledger entry shown in the live event feed.
type Event struct {
	ID        int64     `json:"id"`
	Time      time.Time `json:"time"`
	Kind      EventKind `json:"kind"`
	Outcome   string    `json:"outcome,omitempty"`
	RequestID string    `json:"request_id,omitempty"`
	Category  Category  `json:"category,omitempty"`
	Scenario  string    `json:"scenario,omitempty"`
	Attempts  int       `json:"attempts,omitempty"`
	Retries   int       `json:"retries,omitempty"`
	LatencyMS int64     `json:"latency_ms,omitempty"`
	Degraded  bool      `json:"degraded,omitempty"`
	Message   string    `json:"message"`
}

// CategoryStat is the per-type budget consumption row.
type CategoryStat struct {
	Category      Category `json:"category"`
	Label         string   `json:"label"`
	Terminal      int      `json:"terminal"`
	Events        int      `json:"events"`
	RetryAttempts int      `json:"retry_attempts"`
	BudgetUnits   int      `json:"budget_units"`
	ImpactPP      float64  `json:"impact_pp"`
	BudgetShare   float64  `json:"budget_share"`
	BudgetPercent float64  `json:"budget_percent"`
	Note          string   `json:"note"`
}

// Report is the full /api/budget payload body.
type Report struct {
	GeneratedAt         time.Time      `json:"generated_at"`
	WindowSeconds       int            `json:"window_seconds"`
	SLOTarget           float64        `json:"slo_target"`
	Received            int            `json:"received"`
	Total               int            `json:"total"`
	Success             int            `json:"success"`
	Canceled            int            `json:"canceled"`
	Failed              int            `json:"failed"`
	RetryRecovered      int            `json:"retry_recovered"`
	CircuitRejects      int            `json:"circuit_rejects"`
	DegradedServed      int            `json:"degraded_served"`
	AvailabilityOverall float64        `json:"availability_overall"`
	AvailabilitySLO     float64        `json:"availability_slo"`
	BudgetAllowed       float64        `json:"budget_allowed"`
	BudgetConsumed      int            `json:"budget_consumed"`
	BudgetRemaining     float64        `json:"budget_remaining"`
	BurnRatio           float64        `json:"burn_ratio"`
	BudgetStatus        string         `json:"budget_status"`
	Categories          []CategoryStat `json:"categories"`
	ImpactSummary       []string       `json:"impact_summary"`
	Recent              []Event        `json:"recent"`
}

// InvokeRecord is what the HTTP layer supplies when a scenario finishes.
type InvokeRecord struct {
	RequestID string
	Scenario  string
	Outcome   string // success | failed | canceled
	Category  Category
	Attempts  int
	Retries   int
	LatencyMS int64
	Message   string
	Degraded  bool
}

// Ledger is a mutex-protected sliding-window event store.
type Ledger struct {
	mu     sync.Mutex
	events []Event
	nextID int64
	now    func() time.Time
}

// NewLedger creates an empty ledger using the wall clock.
func NewLedger() *Ledger {
	return &Ledger{now: time.Now}
}

// SetClock overrides the clock (used by tests).
func (l *Ledger) SetClock(fn func() time.Time) {
	l.mu.Lock()
	l.now = fn
	l.mu.Unlock()
}

// Reset clears all events and the id counter.
func (l *Ledger) Reset() {
	l.mu.Lock()
	l.events = nil
	l.nextID = 0
	l.mu.Unlock()
}

func (l *Ledger) appendLocked(ev Event) Event {
	l.nextID++
	ev.ID = l.nextID
	if ev.Time.IsZero() {
		ev.Time = l.now()
	}
	l.events = append(l.events, ev)
	cutoff := l.now().Add(-Window)
	kept := make([]Event, 0, len(l.events))
	for _, e := range l.events {
		if !e.Time.Before(cutoff) {
			kept = append(kept, e)
		}
	}
	l.events = kept
	return ev
}

// RecordInvoke appends the single terminal event for one logical request.
func (l *Ledger) RecordInvoke(rec InvokeRecord) Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.appendLocked(Event{
		Kind:      KindTerminal,
		Outcome:   rec.Outcome,
		RequestID: rec.RequestID,
		Category:  rec.Category,
		Scenario:  rec.Scenario,
		Attempts:  rec.Attempts,
		Retries:   rec.Retries,
		LatencyMS: rec.LatencyMS,
		Degraded:  rec.Degraded,
		Message:   rec.Message,
	})
}

// RecordRetryAttempt appends a feed event for one extra retry HTTP attempt.
func (l *Ledger) RecordRetryAttempt(requestID, scenario string, attempt int, message string) Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.appendLocked(Event{
		Kind:      KindRetryAttempt,
		RequestID: requestID,
		Category:  CategoryRetry,
		Scenario:  scenario,
		Attempts:  attempt,
		Message:   message,
	})
}

// RecordCircuitReject appends a fast-rejection event (circuit open / override pause).
func (l *Ledger) RecordCircuitReject(requestID, message string) Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.appendLocked(Event{
		Kind:      KindCircuitReject,
		RequestID: requestID,
		Message:   message,
	})
}

// Events returns a copy of the current window events (oldest first).
func (l *Ledger) Events() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Event(nil), l.events...)
}
