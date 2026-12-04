package routing

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Decision 记录一次新请求的路由决策，供健康页核对分流结果。
type Decision struct {
	At             time.Time `json:"at"`
	RequestID      string    `json:"request_id"`
	Route          string    `json:"route"`
	Bucket         int       `json:"bucket"`
	Percent        int       `json:"percent"`
	ChosenEndpoint string    `json:"chosen_endpoint"`
	ChosenURL      string    `json:"chosen_url"`
	StatusCode     int       `json:"status_code,omitempty"`
	UpstreamMS     float64   `json:"upstream_ms,omitempty"`
	Error          string    `json:"error,omitempty"`
}

// DecisionRing 保留最近的路由决策。
type DecisionRing struct {
	mu        sync.Mutex
	decisions []Decision
	capacity  int
}

// NewDecisionRing 创建决策环。
func NewDecisionRing(capacity int) *DecisionRing {
	if capacity <= 0 {
		capacity = 200
	}
	return &DecisionRing{capacity: capacity}
}

func (r *DecisionRing) Add(d Decision) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.decisions = append(r.decisions, d)
	if len(r.decisions) > r.capacity {
		r.decisions = r.decisions[len(r.decisions)-r.capacity:]
	}
}

// List 返回最近 limit 条决策（最新在前）。
func (r *DecisionRing) List(limit int) []Decision {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := append([]Decision(nil), r.decisions...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Router 按 routing.json 的流量比例把新请求代理到候选或稳定端点。
type Router struct {
	store   *Store
	ring    *DecisionRing
	counter atomic.Uint64
	client  *http.Client
}

// NewRouter 创建路由代理。
func NewRouter(store *Store) *Router {
	return &Router{
		store:  store,
		ring:   NewDecisionRing(200),
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

// Decisions 返回最近路由决策。
func (r *Router) Decisions(limit int) []Decision { return r.ring.List(limit) }

// Ring 暴露决策环（测试/审计使用）。
func (r *Router) Ring() *DecisionRing { return r.ring }

// ServeHTTP 实现按 JSON 配置分流的反向代理。
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if _, err := r.store.ReloadIfChanged(); err != nil {
		writeRouterError(w, http.StatusInternalServerError, "路由文件读取失败: "+err.Error())
		return
	}
	cfg := r.store.Get()
	route := matchRoute(cfg.Routes, req)
	if route == nil {
		writeRouterError(w, http.StatusNotFound, fmt.Sprintf("没有匹配 %s %s 的路由（请在 routing.json 的 routes 中维护）", req.Method, req.URL.Path))
		return
	}

	percent := cfg.Ramp.TrafficPercent
	requestID := req.Header.Get("X-Request-Id")
	bucket := pickBucket(requestID, &r.counter)
	chooseCandidate := bucket < percent
	endpointID := route.FallbackEndpoint
	if chooseCandidate {
		endpointID = route.CandidateEndpoint
	}
	ep := findEndpoint(cfg.Endpoints, endpointID)
	if ep == nil || !ep.Enabled {
		r.ring.Add(Decision{
			At: time.Now().UTC(), RequestID: requestID, Route: route.Name,
			Bucket: bucket, Percent: percent, ChosenEndpoint: endpointID,
			Error: "路由目标端点不存在或未启用",
		})
		writeRouterError(w, http.StatusBadGateway, "路由目标端点未启用: "+endpointID)
		return
	}

	targetURL := strings.TrimRight(ep.BaseURL, "/") + ep.Path
	decision := Decision{
		At: time.Now().UTC(), RequestID: requestID, Route: route.Name,
		Bucket: bucket, Percent: percent, ChosenEndpoint: ep.ID, ChosenURL: targetURL,
	}

	body, err := io.ReadAll(io.LimitReader(req.Body, 8<<20))
	if err != nil {
		decision.Error = "读取请求体失败: " + err.Error()
		r.ring.Add(decision)
		writeRouterError(w, http.StatusBadRequest, decision.Error)
		return
	}

	upstreamReq, err := http.NewRequestWithContext(req.Context(), req.Method, targetURL, strings.NewReader(string(body)))
	if err != nil {
		decision.Error = err.Error()
		r.ring.Add(decision)
		writeRouterError(w, http.StatusInternalServerError, err.Error())
		return
	}
	copyForwardHeaders(upstreamReq.Header, req.Header)

	start := time.Now()
	resp, err := r.client.Do(upstreamReq)
	decision.UpstreamMS = float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		decision.Error = "上游请求失败: " + err.Error()
		r.ring.Add(decision)
		writeRouterError(w, http.StatusBadGateway, decision.Error)
		return
	}
	defer resp.Body.Close()

	decision.StatusCode = resp.StatusCode
	r.ring.Add(decision)

	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 4096)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return
		}
	}
}

func matchRoute(routes []Route, req *http.Request) *Route {
	for i := range routes {
		rt := &routes[i]
		if rt.MatchPath != req.URL.Path {
			continue
		}
		if rt.Method != "" && rt.Method != req.Method {
			continue
		}
		return rt
	}
	return nil
}

func findEndpoint(endpoints []Endpoint, id string) *Endpoint {
	for i := range endpoints {
		if endpoints[i].ID == id {
			return &endpoints[i]
		}
	}
	return nil
}

// pickBucket 返回 0..99 的确定性分桶：有 X-Request-Id 时用 FNV 哈希，
// 否则用进程内递增计数器，保证 100 个连续请求恰好按 percent 分流。
func pickBucket(requestID string, counter *atomic.Uint64) int {
	if requestID != "" {
		h := fnv.New32a()
		_, _ = h.Write([]byte(requestID))
		return int(h.Sum32() % 100)
	}
	n := counter.Add(1)
	return int((n - 1) % 100)
}

func copyForwardHeaders(dst, src http.Header) {
	for key, values := range src {
		if isHopByHop(key) {
			continue
		}
		for _, v := range values {
			dst.Add(key, v)
		}
	}
}

func copyResponseHeaders(dst, src http.Header) {
	for key, values := range src {
		if isHopByHop(key) {
			continue
		}
		for _, v := range values {
			dst.Add(key, v)
		}
	}
}

func isHopByHop(header string) bool {
	switch strings.ToLower(header) {
	case "connection", "proxy-connection", "keep-alive", "transfer-encoding",
		"upgrade", "trailer", "content-length":
		return true
	default:
		return false
	}
}

func writeRouterError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg})
}
