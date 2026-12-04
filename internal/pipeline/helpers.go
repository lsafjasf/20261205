package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"ebudget/internal/budget"
	"ebudget/internal/model"
)

const defaultAttemptTimeout = 10 * time.Second

func attemptTimeout(p Profile) time.Duration {
	if p.Timeout > 0 {
		return p.Timeout
	}
	return defaultAttemptTimeout
}

func (e *Executor) callModel(ctx context.Context, p Profile, requestID string, attempt int) (int, []byte, error) {
	reqBody := model.InferRequest{
		RequestID: requestID,
		Prompt:    fmt.Sprintf("scenario=%s attempt=%d", p.Scenario, attempt),
		Mode:      p.MockMode,
	}
	if p.MockLatencyMS != nil {
		latency := *p.MockLatencyMS
		reqBody.LatencyMS = &latency
	}
	payload, err := json.Marshal(&reqBody)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.BaseURL+"/mock/v1/infer", bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.Client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

// waitBackoff sleeps after a failed attempt using exponential backoff
// (40ms, 80ms, ...) and aborts promptly when the parent context ends.
func (e *Executor) waitBackoff(ctx context.Context, base time.Duration, failedAttempt int) {
	if base <= 0 {
		base = 40 * time.Millisecond
	}
	wait := base * time.Duration(1<<(failedAttempt-1))
	if wait > 400*time.Millisecond {
		wait = 400 * time.Millisecond
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

// DecodeSchema decodes and validates the contracted model response. It uses
// encoding/json only; a type mismatch surfaces the standard decoder error.
func DecodeSchema(body []byte, out *model.Response) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("JSON 解码失败: %w", err)
	}
	if out.ID == "" || out.Model == "" || out.Output == "" {
		return errors.New("Schema 校验失败: 缺少必填字段 id/model/output")
	}
	return nil
}

// ClassifyContextError maps stdlib context errors to budget categories.
func ClassifyContextError(err error) budget.Category {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return budget.CategoryTimeout
	case errors.Is(err, context.Canceled):
		return budget.CategoryCancel
	default:
		return ""
	}
}

func newRequestID() string {
	return fmt.Sprintf("req-%d", time.Now().UnixNano())
}
