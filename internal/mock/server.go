package mock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Server 是带内存状态与故障控制的本地 mock 控制面。
type Server struct {
	mu     sync.Mutex
	keys   []APIKey
	perms  []ModelPermission
	queues []TaskQueue
	faults map[string]*faultRule
}

type faultRule struct {
	failTimes int
	calls     int
}

// NewServer 创建并播种样例数据的 mock 服务器。
func NewServer() *Server {
	keys, perms, queues := SeedData()
	return &Server{
		keys:   keys,
		perms:  perms,
		queues: queues,
		faults: make(map[string]*faultRule),
	}
}

// Handler 返回注册好全部路由的 http.Handler。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /v1/tenants/{tid}/api-keys", s.handleListKeys)
	mux.HandleFunc("POST /v1/api-keys/{id}/disable", s.handleDisableKey)
	mux.HandleFunc("GET /v1/tenants/{tid}/model-permissions", s.handleListPerms)
	mux.HandleFunc("POST /v1/model-permissions/{id}/revoke", s.handleRevokePerm)
	mux.HandleFunc("GET /v1/tenants/{tid}/queues", s.handleListQueues)
	mux.HandleFunc("POST /v1/queues/{id}/stop", s.handleStopQueue)
	mux.HandleFunc("GET /mock/state", s.handleState)
	mux.HandleFunc("POST /mock/reset", s.handleReset)
	mux.HandleFunc("POST /mock/control/fault", s.handleSetFault)
	mux.HandleFunc("GET /mock/control/faults", s.handleListFaults)
	return logging(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "tenant-mock", "time": time.Now().UTC()})
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	tid := r.PathValue("tid")
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]APIKey, 0, len(s.keys))
	for _, k := range s.keys {
		if k.TenantID == tid {
			out = append(out, k)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tid, "items": out})
}

func (s *Server) handleDisableKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.maybeFault(w, "disable_api_key") {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for i := range s.keys {
		if s.keys[i].ID == id {
			if s.keys[i].Status == "active" {
				s.keys[i].Status = "disabled"
				s.keys[i].DisabledAt = &now
			}
			writeJSON(w, http.StatusOK, s.keys[i])
			return
		}
	}
	writeError(w, http.StatusNotFound, "api key not found: "+id)
}

func (s *Server) handleListPerms(w http.ResponseWriter, r *http.Request) {
	tid := r.PathValue("tid")
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ModelPermission, 0, len(s.perms))
	for _, p := range s.perms {
		if p.TenantID == tid {
			out = append(out, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tid, "items": out})
}

func (s *Server) handleRevokePerm(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.maybeFault(w, "revoke_model_permission") {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for i := range s.perms {
		if s.perms[i].ID == id {
			if s.perms[i].Status == "granted" {
				s.perms[i].Status = "revoked"
				s.perms[i].RevokedAt = &now
			}
			writeJSON(w, http.StatusOK, s.perms[i])
			return
		}
	}
	writeError(w, http.StatusNotFound, "model permission not found: "+id)
}

func (s *Server) handleListQueues(w http.ResponseWriter, r *http.Request) {
	tid := r.PathValue("tid")
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]TaskQueue, 0, len(s.queues))
	for _, q := range s.queues {
		if q.TenantID == tid {
			out = append(out, q)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tid, "items": out})
}

func (s *Server) handleStopQueue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.maybeFault(w, "stop_queue") {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for i := range s.queues {
		if s.queues[i].ID == id {
			if s.queues[i].Status == "running" {
				s.queues[i].Status = "stopped"
				s.queues[i].StoppedAt = &now
			}
			writeJSON(w, http.StatusOK, s.queues[i])
			return
		}
	}
	writeError(w, http.StatusNotFound, "task queue not found: "+id)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"api_keys":          s.keys,
		"model_permissions": s.perms,
		"queues":            s.queues,
	})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys, s.perms, s.queues = SeedData()
	s.faults = make(map[string]*faultRule)
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

func (s *Server) handleSetFault(w http.ResponseWriter, r *http.Request) {
	var ctrl FaultControl
	if err := json.NewDecoder(r.Body).Decode(&ctrl); err != nil {
		writeError(w, http.StatusBadRequest, "invalid fault control body: "+err.Error())
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctrl.FailTimes <= 0 {
		delete(s.faults, ctrl.Action)
	} else {
		s.faults[ctrl.Action] = &faultRule{failTimes: ctrl.FailTimes}
	}
	writeJSON(w, http.StatusOK, map[string]any{"action": ctrl.Action, "fail_times": ctrl.FailTimes})
}

func (s *Server) handleListFaults(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]any{}
	for action, rule := range s.faults {
		out[action] = map[string]int{"fail_times": rule.failTimes, "calls": rule.calls}
	}
	writeJSON(w, http.StatusOK, out)
}

// SetFault 供同进程测试 / 演示直接注入故障。
func (s *Server) SetFault(action string, failTimes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if failTimes <= 0 {
		delete(s.faults, action)
		return
	}
	s.faults[action] = &faultRule{failTimes: failTimes}
}

// maybeFault 在故障窗口内返回 500 并返回 true（调用方应直接 return）。
func (s *Server) maybeFault(w http.ResponseWriter, action string) bool {
	s.mu.Lock()
	rule, ok := s.faults[action]
	if !ok {
		s.mu.Unlock()
		return false
	}
	rule.calls++
	trigger := rule.calls <= rule.failTimes
	s.mu.Unlock()
	if trigger {
		writeError(w, http.StatusInternalServerError,
			fmt.Sprintf("mock injected transient failure for %s (call %d)", action, rule.calls))
		return true
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// logging 是极简请求日志中间件（输出到 stderr 由调用方决定是否包装）。
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}
