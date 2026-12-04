package web

import (
	"net/http"
	"strings"
	"time"

	"ebudget/internal/circuit"
	"ebudget/internal/model"
)

type mockConfigRequest struct {
	Mode      string `json:"mode"`
	LatencyMS int    `json:"latency_ms"`
}

func (s *Server) handleMockGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.mock.GetConfig()})
}

func (s *Server) handleMockSet(w http.ResponseWriter, r *http.Request) {
	var req mockConfigRequest
	if err := decodeBody(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	req.Mode = strings.TrimSpace(req.Mode)
	if !model.ValidMode(req.Mode) {
		writeAPIError(w, http.StatusBadRequest, "不支持的 Mock 模式: "+req.Mode)
		return
	}
	if req.LatencyMS < 0 || req.LatencyMS > 5000 {
		writeAPIError(w, http.StatusBadRequest, "latency_ms 必须在 0..5000 之间")
		return
	}
	cfg := model.Config{Mode: req.Mode, LatencyMS: req.LatencyMS}
	s.mock.SetConfig(cfg)
	s.mock.ResetFlaky()
	s.logger.Printf("mock config updated: mode=%s latency=%dms", cfg.Mode, cfg.LatencyMS)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": cfg})
}

type overrideRequest struct {
	Mode       string `json:"mode"`
	TTLSeconds int    `json:"ttl_seconds"`
	Reason     string `json:"reason"`
	Operator   string `json:"operator"`
}

func (s *Server) handleOverrideGet(w http.ResponseWriter, r *http.Request) {
	saved, err := s.store.Load()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "读取 override.json 失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"override":    saved,
		"file_path":   s.store.Path(),
		"file_exists": s.store.FileExists(),
		"server_time": s.now(),
	})
}

func (s *Server) handleOverrideSet(w http.ResponseWriter, r *http.Request) {
	var req overrideRequest
	if err := decodeBody(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	req.Mode = strings.TrimSpace(req.Mode)
	switch req.Mode {
	case circuit.OverrideHealthy, circuit.OverrideDegrade, circuit.OverridePause:
	default:
		writeAPIError(w, http.StatusBadRequest, "覆盖模式必须是 healthy / degrade / pause")
		return
	}
	if req.TTLSeconds <= 0 {
		req.TTLSeconds = 900
	}
	if req.TTLSeconds > 7*24*3600 {
		writeAPIError(w, http.StatusBadRequest, "ttl_seconds 不能超过 7 天")
		return
	}
	operator := strings.TrimSpace(req.Operator)
	if operator == "" {
		operator = "ui"
	}
	now := s.now()
	override := &circuit.Override{
		Mode:          req.Mode,
		Reason:        strings.TrimSpace(req.Reason),
		Operator:      operator,
		CreatedAt:     now,
		ExpiresAt:     now.Add(time.Duration(req.TTLSeconds) * time.Second),
		ExpiresAtUnix: now.Add(time.Duration(req.TTLSeconds) * time.Second).Unix(),
		TTLSeconds:    req.TTLSeconds,
	}
	if err := s.store.Save(override); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "写入 override.json 失败: "+err.Error())
		return
	}
	s.ctrl.SetOverride(override)
	s.logger.Printf("manual override set: mode=%s ttl=%ds expires=%s",
		override.Mode, override.TTLSeconds, override.ExpiresAt.Format(time.RFC3339))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"override":  override,
		"file_path": s.store.Path(),
		"circuit":   s.ctrl.Snapshot(s.now()),
	})
}

func (s *Server) handleOverrideClear(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Clear(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "删除 override.json 失败: "+err.Error())
		return
	}
	s.ctrl.ClearOverride()
	s.logger.Printf("manual override cleared; restored automatic policy")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"cleared": true,
		"circuit": s.ctrl.Snapshot(s.now()),
	})
}

func (s *Server) handleCircuitConfigGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.ctrl.Config()})
}

func (s *Server) handleCircuitConfig(w http.ResponseWriter, r *http.Request) {
	var cfg circuit.Config
	if err := decodeBody(r, &cfg); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := s.ctrl.UpdateConfig(cfg); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.logger.Printf("circuit config updated: %+v", cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"config":  s.ctrl.Config(),
		"circuit": s.ctrl.Snapshot(s.now()),
	})
}

func (s *Server) handleCircuitReset(w http.ResponseWriter, r *http.Request) {
	s.ctrl.Reset()
	s.logger.Printf("circuit reset to closed (override preserved)")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"reset":   true,
		"circuit": s.ctrl.Snapshot(s.now()),
	})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	s.ledger.Reset()
	s.ctrl.Reset()
	s.mock.SetConfig(model.DefaultConfig())
	s.mock.ResetFlaky()
	now := s.now()
	s.logger.Printf("ledger reset; circuit and mock config restored to defaults")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"reset":   true,
		"budget":  s.ledger.Snapshot(now),
		"circuit": s.ctrl.Snapshot(now),
	})
}
