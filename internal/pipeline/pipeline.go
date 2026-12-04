// Package pipeline executes the four error-budget scenarios with the Go 1.24
// standard library only:
//
//   - retry:      net/http calls against the local mock with exponential
//     backoff and per-request flaky/503 injection;
//   - timeout:    context.WithTimeout cancels the call at the deadline;
//   - schema:     encoding/json decodes and validates the model contract;
//   - cancel:     a cancelable context is aborted mid-flight (user cancel).
//
// The model is always the in-process local mock reached over loopback HTTP,
// never a real external model.
package pipeline

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ebudget/internal/budget"
	"ebudget/internal/model"
)

// TraceEntry is one HTTP attempt recorded for the drill report.
type TraceEntry struct {
	Attempt   int             `json:"attempt"`
	Mode      string          `json:"mode,omitempty"`
	LatencyMS int64           `json:"latency_ms"`
	Status    int             `json:"status"`
	Category  budget.Category `json:"category,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// Result is the classified outcome of one logical scenario request.
type Result struct {
	RequestID string          `json:"request_id"`
	Scenario  string          `json:"scenario"`
	Label     string          `json:"label"`
	Outcome   string          `json:"outcome"` // success | failed | canceled
	Category  budget.Category `json:"category,omitempty"`
	Attempts  int             `json:"attempts"`
	Retries   int             `json:"retries"`
	LatencyMS int64           `json:"latency_ms"`
	Error     string          `json:"error,omitempty"`
	Response  *model.Response `json:"response,omitempty"`
	Trace     []TraceEntry    `json:"trace"`
}

// Profile describes how a scenario is executed.
type Profile struct {
	Scenario      string
	Label         string
	MockMode      string // per-request mock mode hint; "" uses the global config
	MockLatencyMS *int
	MaxAttempts   int
	Timeout       time.Duration // per-attempt deadline; 0 uses a safety default
	CancelAfter   time.Duration // >0 synthesises a user cancellation after this
	BackoffBase   time.Duration
}

// MetaFor returns the execution profile for a named scenario button.
func MetaFor(scenario string) (Profile, bool) {
	latencySlow := 1200
	switch scenario {
	case "ok":
		return Profile{
			Scenario: "ok", Label: "正常请求", MockMode: model.ModeOK,
			MaxAttempts: 1, Timeout: 5 * time.Second,
		}, true
	case "retry_flaky":
		return Profile{
			Scenario: "retry_flaky", Label: "重试后恢复", MockMode: model.ModeRetryFlaky,
			MaxAttempts: 3, Timeout: 5 * time.Second, BackoffBase: 40 * time.Millisecond,
		}, true
	case "retry_exhaust":
		return Profile{
			Scenario: "retry_exhaust", Label: "重试耗尽", MockMode: model.ModeRetryAlways,
			MaxAttempts: 3, Timeout: 5 * time.Second, BackoffBase: 40 * time.Millisecond,
		}, true
	case "timeout":
		return Profile{
			Scenario: "timeout", Label: "超时", MockMode: model.ModeTimeout,
			MaxAttempts: 1, Timeout: 150 * time.Millisecond,
		}, true
	case "schema":
		return Profile{
			Scenario: "schema", Label: "Schema 错误", MockMode: model.ModeSchema,
			MaxAttempts: 1, Timeout: 5 * time.Second,
		}, true
	case "cancel":
		return Profile{
			Scenario: "cancel", Label: "用户取消", MockMode: model.ModeSlow,
			MockLatencyMS: &latencySlow, MaxAttempts: 1,
			CancelAfter: 60 * time.Millisecond, Timeout: 10 * time.Second,
		}, true
	case "probe":
		return Profile{
			Scenario: "probe", Label: "恢复探针", MockMode: "",
			MaxAttempts: 1, Timeout: 500 * time.Millisecond,
		}, true
	default:
		return Profile{}, false
	}
}

// KnownScenarios lists the scenario names accepted by /api/invoke.
func KnownScenarios() []string {
	return []string{"ok", "retry_flaky", "retry_exhaust", "timeout", "schema", "cancel", "probe"}
}

// Executor runs scenario profiles against the local mock over HTTP.
type Executor struct {
	BaseURL string
	Client  *http.Client
}

// NewExecutor builds an executor targeting baseURL (the dashboard itself).
func NewExecutor(baseURL string) *Executor {
	return &Executor{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Client:  &http.Client{},
	}
}

// Execute runs the named scenario and always returns a classified Result.
func (e *Executor) Execute(ctx context.Context, scenario string) *Result {
	profile, ok := MetaFor(scenario)
	if !ok {
		return &Result{
			Scenario: scenario, Label: scenario, Outcome: "failed",
			Category: budget.CategoryRetry, Attempts: 0, Trace: []TraceEntry{},
			Error: "未知场景: " + scenario,
		}
	}
	return e.ExecuteProfile(ctx, profile)
}

// ExecuteProfile runs an explicit profile (used by the simulation scripts).
func (e *Executor) ExecuteProfile(ctx context.Context, p Profile) *Result {
	began := time.Now()
	requestID := newRequestID()
	result := &Result{
		RequestID: requestID, Scenario: p.Scenario, Label: p.Label,
		Attempts: 0, Retries: 0, Trace: []TraceEntry{},
	}

	baseCtx := ctx
	var cancelUser context.CancelFunc
	if p.CancelAfter > 0 {
		baseCtx, cancelUser = context.WithCancel(ctx)
		go func() {
			timer := time.NewTimer(p.CancelAfter)
			defer timer.Stop()
			select {
			case <-timer.C:
				cancelUser()
			case <-ctx.Done():
			}
		}()
		defer cancelUser()
	}

	for attempt := 1; attempt <= p.MaxAttempts; attempt++ {
		attemptCtx, cancelAttempt := context.WithTimeout(baseCtx, attemptTimeout(p))
		attemptStart := time.Now()
		status, body, callErr := e.callModel(attemptCtx, p, requestID, attempt)
		entry := TraceEntry{
			Attempt:   attempt,
			Mode:      p.MockMode,
			LatencyMS: time.Since(attemptStart).Milliseconds(),
			Status:    status,
		}
		cancelAttempt()

		if callErr != nil {
			category := ClassifyContextError(callErr)
			entry.Category = category
			entry.Error = callErr.Error()
			result.Trace = append(result.Trace, entry)
			result.Attempts = attempt
			result.LatencyMS = time.Since(began).Milliseconds()

			if category == budget.CategoryCancel {
				result.Outcome = "canceled"
				result.Category = budget.CategoryCancel
				result.Error = callErr.Error()
				return result
			}
			if category == budget.CategoryTimeout {
				result.Outcome = "failed"
				result.Category = budget.CategoryTimeout
				result.Error = callErr.Error()
				return result
			}
			// Transport-level failure: retry with backoff while attempts remain.
			if attempt < p.MaxAttempts {
				e.waitBackoff(baseCtx, p.BackoffBase, attempt)
				continue
			}
			result.Outcome = "failed"
			result.Category = budget.CategoryRetry
			result.Retries = attempt - 1
			result.Error = fmt.Sprintf("模型调用失败：%v，重试 %d 次后仍失败", callErr, attempt-1)
			return result
		}

		if status >= 500 {
			entry.Error = fmt.Sprintf("mock 返回 HTTP %d", status)
			result.Trace = append(result.Trace, entry)
			result.Attempts = attempt
			if attempt < p.MaxAttempts {
				e.waitBackoff(baseCtx, p.BackoffBase, attempt)
				continue
			}
			result.LatencyMS = time.Since(began).Milliseconds()
			result.Outcome = "failed"
			result.Category = budget.CategoryRetry
			result.Retries = attempt - 1
			result.Error = fmt.Sprintf("模型返回 HTTP %d，重试 %d 次后仍失败", status, attempt-1)
			return result
		}

		if status >= 400 {
			entry.Error = fmt.Sprintf("mock 返回 HTTP %d", status)
			entry.Category = budget.CategorySchema
			result.Trace = append(result.Trace, entry)
			result.Attempts = attempt
			result.LatencyMS = time.Since(began).Milliseconds()
			result.Outcome = "failed"
			result.Category = budget.CategorySchema
			result.Error = fmt.Sprintf("模型返回 HTTP %d（契约/请求错误，重试无效）", status)
			return result
		}

		var response model.Response
		if schemaErr := DecodeSchema(body, &response); schemaErr != nil {
			entry.Category = budget.CategorySchema
			entry.Error = schemaErr.Error()
			result.Trace = append(result.Trace, entry)
			result.Attempts = attempt
			result.LatencyMS = time.Since(began).Milliseconds()
			result.Outcome = "failed"
			result.Category = budget.CategorySchema
			result.Retries = attempt - 1
			result.Error = schemaErr.Error()
			return result
		}

		result.Trace = append(result.Trace, entry)
		result.Attempts = attempt
		result.Retries = attempt - 1
		result.LatencyMS = time.Since(began).Milliseconds()
		result.Outcome = "success"
		result.Response = &response
		return result
	}

	result.Outcome = "failed"
	result.Category = budget.CategoryRetry
	result.Error = "重试预算耗尽"
	result.LatencyMS = time.Since(began).Milliseconds()
	return result
}
