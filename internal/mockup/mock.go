// Package mockup 提供本地模型端点 mock：
// 按时间线或手动指令给出限流（HTTP 429）与结构错误样例，
// 健康阶段返回符合聊天补全契约的 SSE 流（含可测量的首 Token 延迟）。
package mockup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Phase 是 mock 端点所处阶段。
type Phase string

const (
	PhaseAuto      Phase = "auto"      // 按内置时间线推进
	PhaseBaseline  Phase = "baseline"  // 健康基线
	PhaseOutage    Phase = "outage"    // 故障窗口：限流 + 结构错误
	PhaseRecovered Phase = "recovered" // 已恢复健康
)

// Timeline 描述自动剧本中各阶段持续时间。
type Timeline struct {
	Baseline time.Duration
	Outage   time.Duration
}

// DefaultTimeline 是约 18 秒故障剧本的默认时间线（加上放量约 25 秒走完整周期）。
func DefaultTimeline() Timeline {
	return Timeline{Baseline: 4 * time.Second, Outage: 14 * time.Second}
}

// FastTimeline 是测试/演示用压缩剧本（约 4 秒）。
func FastTimeline() Timeline {
	return Timeline{Baseline: 900 * time.Millisecond, Outage: 2600 * time.Millisecond}
}

// State 是 mock 当前状态的可核对快照。
type State struct {
	StartedAt  time.Time `json:"started_at"`
	Now        time.Time `json:"now"`
	Mode       string    `json:"mode"` // auto | override
	Override   string    `json:"override,omitempty"`
	Phase      string    `json:"phase"`
	ElapsedMS  int64     `json:"elapsed_ms"`
	Requests   int64     `json:"requests"`
	BaselineMS int64     `json:"baseline_ms"`
	OutageMS   int64     `json:"outage_ms"`
}

// Server 是本地 mock HTTP 服务。
type Server struct {
	mu       sync.Mutex
	start    time.Time
	timeline Timeline
	override Phase
	requests atomic.Int64
	mux      *http.ServeMux
	srv      *http.Server
}

// New 创建 mock 服务（尚未监听）。
func New(timeline Timeline) *Server {
	s := &Server{
		start:    time.Now(),
		timeline: timeline,
		mux:      http.NewServeMux(),
	}
	s.srv = &http.Server{
		Handler:           s.mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /v1/chat/completions", s.handleCandidate)
	s.mux.HandleFunc("POST /stable/v1/chat/completions", s.handleStable)
	s.mux.HandleFunc("GET /mock/state", s.handleState)
}

// Serve 在给定监听器上提供服务。
func (s *Server) Serve(ln net.Listener) error { return s.srv.Serve(ln) }

// Shutdown 优雅关闭。
func (s *Server) Shutdown(ctx context.Context) error { return s.srv.Shutdown(ctx) }

// Handler 暴露底层 mux（测试或自定义监听时使用）。
func (s *Server) Handler() http.Handler { return s.mux }

// SetOverride 设置手动阶段；传入 PhaseAuto 清除覆盖、回到时间线。
func (s *Server) SetOverride(p Phase) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.override = p
}

// CurrentPhase 返回当前生效阶段。
func (s *Server) CurrentPhase() Phase {
	s.mu.Lock()
	override := s.override
	tl := s.timeline
	start := s.start
	s.mu.Unlock()
	if override != "" && override != PhaseAuto {
		return override
	}
	elapsed := time.Since(start)
	if elapsed < tl.Baseline {
		return PhaseBaseline
	}
	if elapsed < tl.Baseline+tl.Outage {
		return PhaseOutage
	}
	return PhaseRecovered
}

// State 返回可 JSON 序列化的状态。
func (s *Server) State() State {
	phase := s.CurrentPhase()
	s.mu.Lock()
	override := s.override
	tl := s.timeline
	start := s.start
	s.mu.Unlock()
	mode := "auto"
	ov := ""
	if override != "" && override != PhaseAuto {
		mode = "override"
		ov = string(override)
	}
	now := time.Now()
	return State{
		StartedAt:  start.UTC(),
		Now:        now.UTC(),
		Mode:       mode,
		Override:   ov,
		Phase:      string(phase),
		ElapsedMS:  now.Sub(start).Milliseconds(),
		Requests:   s.requests.Load(),
		BaselineMS: tl.Baseline.Milliseconds(),
		OutageMS:   tl.Outage.Milliseconds(),
	}
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.State())
}

// handleCandidate 是受监控的模型端点：故障窗口按请求序号循环给出
// 429 限流、空 choices 结构错误、破损 SSE 结构错误三类样例。
func (s *Server) handleCandidate(w http.ResponseWriter, r *http.Request) {
	seq := s.requests.Add(1)
	phase := s.CurrentPhase()
	w.Header().Set("X-Mock-Phase", string(phase))
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))

	if phase == PhaseOutage {
		s.writeFaultSample(w, r, seq)
		return
	}
	s.writeHealthyStream(w, r, seq, "mock-model", []string{"模型", "端点", "已恢复", "逐步放量", "健康曲线", "JSON 维护"})
}

// handleStable 是路由文件中的稳定基线端点，始终健康。
func (s *Server) handleStable(w http.ResponseWriter, r *http.Request) {
	seq := s.requests.Add(1)
	w.Header().Set("X-Mock-Phase", string(PhaseRecovered))
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
	s.writeHealthyStream(w, r, seq, "mock-stable", []string{"stable", "ok"})
}

func (s *Server) writeFaultSample(w http.ResponseWriter, r *http.Request, seq int64) {
	switch seq % 4 {
	case 0, 2:
		// 限流样例：标准 429 + Retry-After。
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":                "rate_limit_exceeded",
				"message":             "本地 mock 限流样例：请求超过配额 (HTTP 429)",
				"retry_after_seconds": 2,
				"sample_seq":          seq,
			},
		})
	case 1:
		// 结构错误样例 A：HTTP 200 但 choices 为空，不符合聊天补全契约。
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      fmt.Sprintf("broken-empty-choices-%d", seq),
			"object":  "chat.completion",
			"model":   "mock-model",
			"choices": []any{},
			"note":    "结构错误样例：choices 为空",
		})
	default:
		// 结构错误样例 B：SSE 载荷被截断，不是合法 JSON。
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"id\":\"broken-sse\",\"choices\":[{\"delta\":{\"content\":\"")
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = io.WriteString(w, "\n\ndata: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}
}

// writeHealthyStream 输出契约正确的 SSE 流，并模拟可测的首 Token 延迟。
func (s *Server) writeHealthyStream(w http.ResponseWriter, r *http.Request, seq int64, model string, tokens []string) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	writeChunk := func(delta map[string]any) {
		chunk := map[string]any{
			"id":      fmt.Sprintf("chatcmpl-mock-%d", seq),
			"object":  "chat.completion.chunk",
			"model":   model,
			"choices": []map[string]any{{"index": 0, "delta": delta}},
		}
		raw, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
		if flusher != nil {
			flusher.Flush()
		}
	}

	writeChunk(map[string]any{"role": "assistant", "content": ""})

	// 首 Token 延迟：80~240ms 的确定性抖动。
	ttft := 80*time.Millisecond + time.Duration(seq%5)*40*time.Millisecond
	if !sleepContext(r.Context(), ttft) {
		return
	}
	for i, token := range tokens {
		writeChunk(map[string]any{"content": token})
		if i < len(tokens)-1 && !sleepContext(r.Context(), 45*time.Millisecond) {
			return
		}
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
