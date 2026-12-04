package pipeline

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ebudget/internal/budget"
	"ebudget/internal/model"
)

func newTestExecutor(t *testing.T) *Executor {
	t.Helper()
	mockModel := model.New(model.DefaultConfig())
	server := httptest.NewServer(mockModel)
	t.Cleanup(server.Close)
	return NewExecutor(server.URL)
}

func TestOKScenario(t *testing.T) {
	exec := newTestExecutor(t)
	res := exec.Execute(context.Background(), "ok")
	if res.Outcome != "success" || res.Attempts != 1 || res.Retries != 0 {
		t.Fatalf("ok result = %+v", res)
	}
	if res.Response == nil || res.Response.Model != model.ModelName || res.Response.Output == "" {
		t.Fatalf("missing mock response: %+v", res.Response)
	}
	if len(res.Trace) != 1 || res.Trace[0].Status != 200 {
		t.Fatalf("trace = %+v", res.Trace)
	}
}

func TestRetryFlakyRecovers(t *testing.T) {
	exec := newTestExecutor(t)
	res := exec.Execute(context.Background(), "retry_flaky")
	if res.Outcome != "success" {
		t.Fatalf("retry_flaky outcome=%s category=%s error=%s", res.Outcome, res.Category, res.Error)
	}
	if res.Attempts != 3 || res.Retries != 2 {
		t.Fatalf("attempts/retries = %d/%d, want 3/2", res.Attempts, res.Retries)
	}
	var saw503, saw200 bool
	for _, tr := range res.Trace {
		if tr.Status == 503 {
			saw503 = true
		}
		if tr.Status == 200 {
			saw200 = true
		}
	}
	if !saw503 || !saw200 {
		t.Fatalf("trace should include 503 then 200: %+v", res.Trace)
	}
}

func TestRetryExhaustClassified(t *testing.T) {
	exec := newTestExecutor(t)
	res := exec.Execute(context.Background(), "retry_exhaust")
	if res.Outcome != "failed" || res.Category != budget.CategoryRetry {
		t.Fatalf("result = %+v", res)
	}
	if res.Attempts != 3 || res.Retries != 2 {
		t.Fatalf("attempts/retries = %d/%d want 3/2", res.Attempts, res.Retries)
	}
	if !strings.Contains(res.Error, "HTTP 503") {
		t.Fatalf("error should mention HTTP 503: %q", res.Error)
	}
}

func TestTimeoutUsesContextDeadline(t *testing.T) {
	exec := newTestExecutor(t)
	start := time.Now()
	res := exec.Execute(context.Background(), "timeout")
	elapsed := time.Since(start)
	if res.Outcome != "failed" || res.Category != budget.CategoryTimeout {
		t.Fatalf("timeout result = %+v", res)
	}
	if elapsed < 100*time.Millisecond || elapsed > time.Second {
		t.Fatalf("timeout scenario took %v, expected ~150ms deadline", elapsed)
	}
	if !strings.Contains(res.Error, "context deadline exceeded") {
		t.Fatalf("error should wrap context deadline: %q", res.Error)
	}
	if len(res.Trace) != 1 || res.Trace[0].Category != budget.CategoryTimeout || res.Trace[0].Status != 0 {
		t.Fatalf("timeout trace = %+v", res.Trace)
	}
}

func TestSchemaErrorClassified(t *testing.T) {
	exec := newTestExecutor(t)
	res := exec.Execute(context.Background(), "schema")
	if res.Outcome != "failed" || res.Category != budget.CategorySchema {
		t.Fatalf("schema result = %+v", res)
	}
	if !strings.Contains(res.Error, "JSON 解码失败") || !strings.Contains(res.Error, "output") {
		t.Fatalf("schema error should show decoder detail: %q", res.Error)
	}
	if res.Attempts != 1 {
		t.Fatalf("schema errors must not retry, attempts=%d", res.Attempts)
	}
}

func TestUserCancelClassified(t *testing.T) {
	exec := newTestExecutor(t)
	start := time.Now()
	res := exec.Execute(context.Background(), "cancel")
	elapsed := time.Since(start)
	if res.Outcome != "canceled" || res.Category != budget.CategoryCancel {
		t.Fatalf("cancel result = %+v", res)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("cancel should abort after ~60ms, took %v", elapsed)
	}
	if !strings.Contains(res.Error, "context canceled") {
		t.Fatalf("cancel error should mention context canceled: %q", res.Error)
	}
}

func TestUnknownScenario(t *testing.T) {
	exec := newTestExecutor(t)
	res := exec.Execute(context.Background(), "nope")
	if res.Outcome != "failed" {
		t.Fatalf("unknown scenario outcome=%s", res.Outcome)
	}
}
