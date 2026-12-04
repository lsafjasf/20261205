// Package model is the local, dependency-free mock model. It replaces any
// real model endpoint: the Go pipeline calls it over loopback HTTP using the
// standard library, and it can inject ok / slow / timeout / schema /
// flaky-503 / always-503 behaviour for the four error-budget categories.
package model

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	// ModelName is the advertised mock model identifier.
	ModelName = "local-mock-model-1.0"
	// FallbackModelName identifies the degraded cache-style fallback.
	FallbackModelName = "local-fallback-mock"
)

// Mock modes.
const (
	ModeOK          = "ok"
	ModeSlow        = "slow"
	ModeTimeout     = "timeout"
	ModeSchema      = "schema"
	ModeRetryFlaky  = "retry_flaky"
	ModeRetryAlways = "retry_always"
)

// Config is the global mock behaviour used by plain probes.
type Config struct {
	Mode      string `json:"mode"`
	LatencyMS int    `json:"latency_ms"`
}

// DefaultConfig is ok with a small simulated latency.
func DefaultConfig() Config { return Config{Mode: ModeOK, LatencyMS: 10} }

// ValidMode reports whether m is a supported mock mode.
func ValidMode(m string) bool {
	switch m {
	case ModeOK, ModeSlow, ModeTimeout, ModeSchema, ModeRetryFlaky, ModeRetryAlways:
		return true
	default:
		return false
	}
}

// InferRequest is the mock inference request body. Per-request Mode/Latency
// override the global config so scenario buttons are deterministic.
type InferRequest struct {
	RequestID string `json:"request_id"`
	Prompt    string `json:"prompt"`
	Mode      string `json:"mode"`
	LatencyMS *int   `json:"latency_ms"`
}

// Response is the contracted model output.
type Response struct {
	ID         string    `json:"id"`
	Model      string    `json:"model"`
	Output     string    `json:"output"`
	Tokens     int       `json:"tokens"`
	Confidence float64   `json:"confidence"`
	CreatedAt  time.Time `json:"created_at"`
}

// Mock is the local model server.
type Mock struct {
	mu    sync.RWMutex
	cfg   Config
	flaky map[string]int
	now   func() time.Time
}

// New creates a mock with the given initial config.
func New(cfg Config) *Mock {
	if cfg.Mode == "" {
		cfg = DefaultConfig()
	}
	return &Mock{cfg: cfg, flaky: make(map[string]int), now: time.Now}
}

// SetConfig updates the global mock configuration.
func (m *Mock) SetConfig(cfg Config) {
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()
}

// GetConfig returns the current global configuration.
func (m *Mock) GetConfig() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// ResetFlaky clears per-request flaky counters (used by /api/reset).
func (m *Mock) ResetFlaky() {
	m.mu.Lock()
	m.flaky = make(map[string]int)
	m.mu.Unlock()
}

// ServeHTTP implements http.Handler for POST /mock/v1/infer.
func (m *Mock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "only POST is allowed"})
		return
	}
	var req InferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
		return
	}
	now := m.now()
	if req.RequestID == "" {
		req.RequestID = fmt.Sprintf("mock-%d", now.UnixNano())
	}

	cfg := m.GetConfig()
	mode := req.Mode
	if mode == "" {
		mode = cfg.Mode
	}
	latencyMS := cfg.LatencyMS
	if req.LatencyMS != nil {
		latencyMS = *req.LatencyMS
	}

	switch mode {
	case ModeRetryAlways:
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "mock 返回 HTTP 503", "mode": mode, "request_id": req.RequestID,
		})
		return
	case ModeRetryFlaky:
		m.mu.Lock()
		m.flaky[req.RequestID]++
		call := m.flaky[req.RequestID]
		m.mu.Unlock()
		if call <= 2 {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"error": "mock 返回 HTTP 503", "mode": mode, "request_id": req.RequestID, "call": call,
			})
			return
		}
		m.mu.Lock()
		delete(m.flaky, req.RequestID)
		m.mu.Unlock()
		m.sleepOrCancel(r.Context(), time.Duration(latencyMS)*time.Millisecond)
		m.writeOK(w, req.RequestID, "retry-flaky-recovered", now)
		return
	case ModeTimeout:
		// Longer than the pipeline's 150ms deadline; the client context
		// cancels the call while the handler is sleeping.
		m.sleepOrCancel(r.Context(), 800*time.Millisecond)
		m.writeOK(w, req.RequestID, ModeTimeout, now)
		return
	case ModeSlow:
		m.sleepOrCancel(r.Context(), time.Duration(maxInt(latencyMS, 1))*time.Millisecond)
		m.writeOK(w, req.RequestID, ModeSlow, now)
		return
	case ModeSchema:
		m.writeBrokenSchema(w, req.RequestID, now)
		return
	case ModeOK:
		fallthrough
	default:
		m.sleepOrCancel(r.Context(), time.Duration(maxInt(latencyMS, 0))*time.Millisecond)
		m.writeOK(w, req.RequestID, ModeOK, now)
	}
}

func (m *Mock) writeOK(w http.ResponseWriter, requestID, label string, now time.Time) {
	resp := Response{
		ID:         "mock-" + requestID,
		Model:      ModelName,
		Output:     fmt.Sprintf("本地 Mock 推理结果（%s）：request=%s", label, requestID),
		Tokens:     20 + len(requestID)%25,
		Confidence: 0.92,
		CreatedAt:  now.UTC(),
	}
	writeJSON(w, http.StatusOK, resp)
}

// writeBrokenSchema returns HTTP 200 with a body that violates the contracted
// Response schema (output is a number instead of a string). encoding/json
// rejects it in the pipeline, producing a category=schema event.
func (m *Mock) writeBrokenSchema(w http.ResponseWriter, requestID string, now time.Time) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"id":%q,"model":%q,"output":42,"tokens":39,"confidence":0.92,"created_at":%q}`+"\n",
		"mock-"+requestID, ModelName, now.UTC().Format(time.RFC3339Nano))
}

// FallbackResponse builds the canned degraded answer served by the local mock.
func (m *Mock) FallbackResponse(requestID string, now time.Time) *Response {
	return &Response{
		ID:         "fb-" + requestID,
		Model:      FallbackModelName,
		Output:     "【本地降级兜底】真实模型连续失败，已由本地 Mock 返回缓存式兜底结果，服务保持可用。",
		Tokens:     0,
		Confidence: 0,
		CreatedAt:  now.UTC(),
	}
}

func (m *Mock) sleepOrCancel(ctx interface{ Done() <-chan struct{} }, d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
