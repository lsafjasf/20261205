// Package server 装配预算引擎、持久化存储与本地 mock，对外提供 JSON 接口。
package server

import (
	"contextbudget/internal/budget"
	"contextbudget/internal/mock"
	"contextbudget/internal/tokens"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Server 持有共享状态与并发保护。
type Server struct {
	engine *budget.Engine
	store  *budget.Store
	mock   *mock.Compressor
	mu     sync.Mutex
}

// New 装配服务；状态文件不存在时自动种子化。
func New(store *budget.Store) (*Server, error) {
	c := tokens.New()
	if _, err := store.Load(c); err != nil {
		return nil, err
	}
	s := &Server{
		engine: budget.NewEngine(c),
		store:  store,
		mock:   mock.New(c),
	}
	return s, nil
}

// stateResponse 是 GET /api/state 的负载，包含总览、块、快照、回执、失败。
type stateResponse struct {
	Engine  tokens.Engine  `json:"engine"`
	Summary budget.Summary `json:"summary"`
	State   *budget.State  `json:"state"`
}

// mutationResponse 是变更接口的统一返回，前端据此即时刷新。
type mutationResponse struct {
	Receipt *budget.Receipt       `json:"receipt,omitempty"`
	Failure *budget.FailureRecord `json:"failure,omitempty"`
	State   stateResponse         `json:"state"`
}

// Handler 注册全部路由，静态资源由调用方通过 webHandler 注入。
func (s *Server) Handler(webHandler http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("POST /api/blocks/{key}/allocation", s.handleAdjust)
	mux.HandleFunc("POST /api/blocks/{key}/content", s.handleContent)
	mux.HandleFunc("POST /api/blocks/{key}/lock", s.handleLock)
	mux.HandleFunc("POST /api/snapshots", s.handleSnapshot)
	mux.HandleFunc("POST /api/blocks/{key}/compress", s.handleCompress)
	if webHandler != nil {
		mux.Handle("GET /", webHandler)
	}
	return mux
}

func (s *Server) loadState() (*budget.State, error) {
	return s.store.Load(tokens.New())
}

func (s *Server) fullState(st *budget.State) stateResponse {
	return stateResponse{
		Engine:  tokens.New().EngineInfo(),
		Summary: s.engine.Summarize(st),
		State:   st,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.fullState(st))
}

type adjustRequest struct {
	Allocated int `json:"allocated"`
}

func (s *Server) handleAdjust(w http.ResponseWriter, r *http.Request) {
	var req adjustRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}
	s.mutate(w, r, func(st *budget.State) (*budget.Receipt, *budget.FailureRecord) {
		return s.engine.Adjust(st, r.PathValue("key"), req.Allocated)
	})
}

type contentRequest struct {
	Content string `json:"content"`
}

func (s *Server) handleContent(w http.ResponseWriter, r *http.Request) {
	var req contentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}
	s.mutate(w, r, func(st *budget.State) (*budget.Receipt, *budget.FailureRecord) {
		return s.engine.SetContent(st, r.PathValue("key"), req.Content)
	})
}

type lockRequest struct {
	Locked bool `json:"locked"`
}

func (s *Server) handleLock(w http.ResponseWriter, r *http.Request) {
	var req lockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}
	s.mutate(w, r, func(st *budget.State) (*budget.Receipt, *budget.FailureRecord) {
		return s.engine.SetLocked(st, r.PathValue("key"), req.Locked)
	})
}

type snapshotRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	var req snapshotRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Reason == "" {
		req.Reason = "手动快照"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	snap := s.engine.CreateSnapshot(st, req.Reason)
	if err := s.store.Save(st); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot": snap,
		"state":    s.fullState(st),
	})
}

func (s *Server) handleCompress(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	s.mu.Lock()
	st, err := s.loadState()
	if err != nil {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if b := s.engine.Block(st, key); b == nil {
		s.mu.Unlock()
		writeError(w, http.StatusNotFound, "预算块不存在")
		return
	} else if b.Derived {
		s.mu.Unlock()
		writeError(w, http.StatusBadRequest, "保留空间没有可压缩内容")
		return
	}
	if !s.engine.MarkProcessing(st, key, true) {
		s.mu.Unlock()
		writeError(w, http.StatusBadRequest, "无法标记处理状态")
		return
	}
	if err := s.store.Save(st); err != nil {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.Unlock()

	// 模拟本地异步压缩：短暂处理中状态后落真实差异，前端轮询即时刷新。
	go func() {
		time.Sleep(600 * time.Millisecond)
		s.mu.Lock()
		defer s.mu.Unlock()
		st, err := s.loadState()
		if err != nil {
			return
		}
		s.engine.CompressBlock(st, key, s.mock)
		_ = s.store.Save(st)
	}()

	writeJSON(w, http.StatusAccepted, map[string]string{
		"status": "processing",
		"block":  key,
	})
}

// mutate 统一处理同步变更：加锁、执行、持久化、返回回执与最新状态。
func (s *Server) mutate(
	w http.ResponseWriter,
	r *http.Request,
	apply func(*budget.State) (*budget.Receipt, *budget.FailureRecord),
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	receipt, failure := apply(st)
	if err := s.store.Save(st); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	status := http.StatusOK
	if receipt != nil && !receipt.Accepted {
		status = http.StatusConflict
	}
	writeJSON(w, status, mutationResponse{
		Receipt: receipt,
		Failure: failure,
		State:   s.fullState(st),
	})
}
