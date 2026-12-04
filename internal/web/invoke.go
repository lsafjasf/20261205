package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"ebudget/internal/budget"
	"ebudget/internal/circuit"
	"ebudget/internal/pipeline"
)

// SimStep is one step of a simulation / invoke response. The top-level
// circuit_state is the gate decision BEFORE the step; embedded circuit is
// the snapshot AFTER recording the outcome (matching the live trajectory).
type SimStep struct {
	OK             bool             `json:"ok"`
	Outcome        string           `json:"outcome"`
	Reason         string           `json:"reason,omitempty"`
	CircuitState   string           `json:"circuit_state"`
	DecisionSource string           `json:"decision_source"`
	Degraded       bool             `json:"degraded"`
	Result         *pipeline.Result `json:"result,omitempty"`
	Circuit        circuit.Snapshot `json:"circuit"`
}

type invokeRequest struct {
	Scenario string `json:"scenario"`
}

func (s *Server) handleInvoke(w http.ResponseWriter, r *http.Request) {
	var req invokeRequest
	if r.Body != nil {
		if err := decodeBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
			return
		}
	}
	scenario := req.Scenario
	if scenario == "" {
		scenario = "probe"
	}
	if _, ok := pipeline.MetaFor(scenario); !ok {
		writeAPIError(w, http.StatusBadRequest,
			fmt.Sprintf("未知场景 %q，可选：%v", scenario, pipeline.KnownScenarios()))
		return
	}
	step := s.invokeStep(r.Context(), scenario, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true, // the request was handled; business outcome is in `outcome`
		"outcome":         step.Outcome,
		"reason":          step.Reason,
		"circuit_state":   step.CircuitState,
		"decision_source": step.DecisionSource,
		"degraded":        step.Degraded,
		"result":          step.Result,
		"circuit":         step.Circuit,
	})
}

// invokeStep runs one request through the circuit gate and records it.
// modeOverride (used by the outage drill) forces the mock fault mode.
func (s *Server) invokeStep(ctx context.Context, scenario, modeOverride string) SimStep {
	now := s.now()
	decision := s.ctrl.Gate(now)
	step := SimStep{
		Outcome:        "success",
		CircuitState:   decision.EffectiveState,
		DecisionSource: decision.Source,
	}

	switch decision.Action {
	case circuit.ActionReject:
		requestID := fmt.Sprintf("reject-%d", now.UnixNano())
		s.ledger.RecordCircuitReject(requestID, decision.Reason)
		step.OK = false
		step.Outcome = "rejected"
		step.Reason = decision.Reason
		step.Circuit = s.ctrl.Snapshot(s.now())
		return step

	case circuit.ActionFallback:
		requestID := fmt.Sprintf("fb-%s", now.Format("150405.000000"))
		res := s.fallbackResult(scenario, requestID, now)
		s.recordResult(res, true, now)
		step.OK = true
		step.Degraded = true
		step.Reason = decision.Reason
		step.Result = res
		step.Circuit = s.ctrl.Snapshot(s.now())
		return step

	default: // proceed to the real (local mock) pipeline
		var res *pipeline.Result
		if modeOverride != "" {
			profile, ok := pipeline.MetaFor(scenario)
			if !ok {
				profile = pipeline.Profile{Scenario: scenario, Label: scenario, MaxAttempts: 1}
			}
			profile.MockMode = modeOverride
			profile.MaxAttempts = 1
			res = s.exec.ExecuteProfile(ctx, profile)
		} else {
			res = s.exec.Execute(ctx, scenario)
		}
		s.recordResult(res, false, now)
		step.OK = res.Outcome == "success"
		step.Outcome = res.Outcome
		step.Result = res
		step.Circuit = s.ctrl.Snapshot(s.now())
		return step
	}
}

func (s *Server) fallbackResult(scenario, requestID string, now time.Time) *pipeline.Result {
	resp := s.mock.FallbackResponse(requestID, now)
	return &pipeline.Result{
		RequestID: requestID,
		Scenario:  scenario,
		Label:     "本地降级兜底",
		Outcome:   "success",
		Attempts:  1,
		Retries:   0,
		LatencyMS: 1,
		Response:  resp,
		Trace: []pipeline.TraceEntry{{
			Attempt: 1, Mode: "fallback", LatencyMS: 1, Status: http.StatusOK,
		}},
	}
}

// recordResult writes the terminal event, retry feed events and circuit
// transition for one finished pipeline result.
func (s *Server) recordResult(res *pipeline.Result, degraded bool, now time.Time) {
	message := terminalMessage(res, degraded)
	s.ledger.RecordInvoke(budget.InvokeRecord{
		RequestID: res.RequestID,
		Scenario:  res.Scenario,
		Outcome:   res.Outcome,
		Category:  res.Category,
		Attempts:  res.Attempts,
		Retries:   res.Retries,
		LatencyMS: res.LatencyMS,
		Message:   message,
		Degraded:  degraded,
	})
	for _, trace := range res.Trace {
		if trace.Attempt > 1 {
			s.ledger.RecordRetryAttempt(res.RequestID, res.Scenario, trace.Attempt, retryAttemptMessage(trace))
		}
	}
	switch res.Outcome {
	case "canceled":
		s.ctrl.RecordCancel()
	case "failed":
		s.ctrl.RecordFailure(now)
	case "success":
		if degraded {
			s.ctrl.RecordDegradedServe()
		} else {
			s.ctrl.RecordSuccess(now)
		}
	}
}

func terminalMessage(res *pipeline.Result, degraded bool) string {
	if degraded {
		return "降级兜底响应成功（本地 Mock）"
	}
	switch res.Outcome {
	case "failed":
		return res.Error
	case "canceled":
		return fmt.Sprintf("用户取消：请求在 %dms 后被 context 取消（%s）", res.LatencyMS, res.Category)
	case "success":
		if res.Retries > 0 {
			return fmt.Sprintf("%s成功：重试 %d 次后恢复（%dms）", res.Label, res.Retries, res.LatencyMS)
		}
		return fmt.Sprintf("%s成功（%dms）", res.Label, res.LatencyMS)
	default:
		return res.Label
	}
}

func retryAttemptMessage(trace pipeline.TraceEntry) string {
	switch {
	case trace.Error != "":
		return fmt.Sprintf("第 %d 次尝试失败：%s", trace.Attempt, trace.Error)
	case trace.Status == http.StatusOK:
		return fmt.Sprintf("第 %d 次重试成功（%dms）", trace.Attempt, trace.LatencyMS)
	default:
		return fmt.Sprintf("第 %d 次尝试返回 HTTP %d（%dms）", trace.Attempt, trace.Status, trace.LatencyMS)
	}
}

// StartProbeLoop runs the background recovery prober. It only sends real
// probes while the automatic breaker is degraded or half-open.
func (s *Server) StartProbeLoop(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(s.probeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.probeTick(ctx)
			}
		}
	}()
}

func (s *Server) probeTick(ctx context.Context) {
	now := s.now()
	if !s.ctrl.ShouldRunProbe(now) {
		return
	}
	res := s.exec.Execute(ctx, "probe")
	s.recordResult(res, false, s.now())
}

// MixedScript is the fixed 14-step taxonomy drill shown on the budget page.
func MixedScript() []string {
	return []string{
		"ok", "ok",
		"retry_flaky", "retry_flaky",
		"timeout", "schema", "cancel",
		"retry_exhaust",
		"ok",
		"timeout", "schema", "cancel",
		"retry_flaky",
		"ok",
	}
}
