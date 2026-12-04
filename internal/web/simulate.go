package web

import (
	"context"
	"net/http"
	"time"

	"ebudget/internal/circuit"
	"ebudget/internal/model"
	"ebudget/internal/pipeline"
)

type simulateRequest struct {
	Preset string `json:"preset"`
	Mode   string `json:"mode"`
	Count  int    `json:"count"`
}

func (s *Server) handleSimulate(w http.ResponseWriter, r *http.Request) {
	var req simulateRequest
	if err := decodeBody(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	ctx := r.Context()
	switch req.Preset {
	case "mixed":
		s.simMixed(w, ctx)
	case "outage":
		s.simOutage(w, ctx, req)
	case "recover":
		s.simRecover(w, ctx)
	default:
		writeAPIError(w, http.StatusBadRequest, "preset 必须是 mixed / outage / recover")
	}
}

// simMixed runs the fixed 14-step taxonomy drill directly through the real
// pipeline (gate bypassed so every category is exercised regardless of the
// current breaker state) and records everything in the budget ledger.
func (s *Server) simMixed(w http.ResponseWriter, ctx context.Context) {
	script := MixedScript()
	steps := make([]SimStep, 0, len(script))
	for _, scenario := range script {
		now := s.now()
		res := s.exec.Execute(ctx, scenario)
		s.recordResult(res, false, now)
		after := s.ctrl.Snapshot(s.now())
		steps = append(steps, SimStep{
			OK:             res.Outcome == "success",
			Outcome:        res.Outcome,
			CircuitState:   after.EffectiveState,
			DecisionSource: "drill",
			Result:         res,
			Circuit:        after,
		})
	}
	now := s.now()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"preset":  "mixed",
		"message": "全类型演练完成：14 个请求真实经过重试/超时/Schema/取消管线，四类预算消耗已分类入账。",
		"steps":   steps,
		"budget":  s.ledger.Snapshot(now),
		"circuit": s.ctrl.Snapshot(now),
	})
}

// simOutage drives `count` gated probes against a persistent mock fault.
// With the default thresholds (degrade=3, pause=5) and count=6 the first
// three failures close->degrade the breaker and the remaining requests are
// served by the local fallback, reproducing the outage trajectory.
func (s *Server) simOutage(w http.ResponseWriter, ctx context.Context, req simulateRequest) {
	count := req.Count
	if count <= 0 {
		count = 6
	}
	if count > 20 {
		count = 20
	}
	mode := req.Mode
	if mode == "" {
		mode = model.ModeRetryAlways
	}
	if !model.ValidMode(mode) {
		mode = model.ModeRetryAlways
	}

	steps := make([]SimStep, 0, count)
	for i := 0; i < count; i++ {
		steps = append(steps, s.invokeStep(ctx, "probe", mode))
	}
	now := s.now()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"preset":  "outage",
		"mode":    mode,
		"message": "连续失败演练完成：观察降级/暂停状态与稳定窗口恢复流程。",
		"steps":   steps,
		"budget":  s.ledger.Snapshot(now),
		"circuit": s.ctrl.Snapshot(now),
	})
}

// simRecover seeds an open breaker when needed, restores the mock to healthy,
// then drives the cooldown and stable window with gated probes until the
// breaker closes or the 25s drill deadline is reached.
func (s *Server) simRecover(w http.ResponseWriter, ctx context.Context) {
	starting := s.ctrl.Snapshot(s.now())
	if starting.OverrideActive {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"preset":  "recover",
			"message": "人工覆盖生效中，恢复演练由覆盖模式主导；请先在可用性页清除覆盖，再运行恢复演练。",
			"steps":   []SimStep{},
			"budget":  s.ledger.Snapshot(s.now()),
			"circuit": starting,
		})
		return
	}
	if !starting.OverrideActive &&
		(starting.AutoState == circuit.StateClosed || starting.AutoState == circuit.StateDegraded) {
		cfg := s.ctrl.Config()
		seedCount := cfg.PauseAfter + 1
		profile, _ := pipeline.MetaFor("probe")
		profile.MockMode = model.ModeRetryAlways
		profile.MaxAttempts = 1
		for i := 0; i < seedCount; i++ {
			res := s.exec.ExecuteProfile(ctx, profile)
			s.recordResult(res, false, s.now())
		}
	}

	// The model side is healthy again: probes should now succeed.
	s.mock.SetConfig(model.DefaultConfig())
	s.mock.ResetFlaky()

	steps := make([]SimStep, 0, 24)
	deadline := time.Now().Add(25 * time.Second)
	closed := false
	for time.Now().Before(deadline) {
		step := s.invokeStep(ctx, "probe", "")
		steps = append(steps, step)
		if step.Circuit.EffectiveState == string(circuit.StateClosed) && !step.Circuit.OverrideActive {
			closed = true
			break
		}
		select {
		case <-time.After(s.recoverPause):
		case <-ctx.Done():
		}
	}

	now := s.now()
	message := "恢复演练完成：断路器已在冷却 + 稳定窗口后闭合。"
	if !closed {
		message = "恢复演练结束：仍在冷却/稳定窗口中，可轮询可用性页观察自动恢复。"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"preset":  "recover",
		"message": message,
		"steps":   steps,
		"budget":  s.ledger.Snapshot(now),
		"circuit": s.ctrl.Snapshot(now),
	})
}
