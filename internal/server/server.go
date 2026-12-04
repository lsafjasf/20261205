// Package server exposes the trajectory scoring service over HTTP
// using only the Go standard library.
package server

import (
	"encoding/json"
	"net/http"
	"time"

	"trajectory-scorer/internal/auth"
	"trajectory-scorer/internal/mock"
	"trajectory-scorer/internal/model"
	"trajectory-scorer/internal/rules"
	"trajectory-scorer/internal/scoring"
	"trajectory-scorer/internal/store"
)

// Server wires mock data, rules, scorer, store and auth together.
type Server struct {
	mocks  *mock.Store
	rules  *rules.Set
	store  *store.Store
	auth   *auth.Authenticator
	mux    *http.ServeMux
	nowFn  func() time.Time
}

// New builds a Server and registers routes.
func New(m *mock.Store, rs *rules.Set, st *store.Store, a *auth.Authenticator) *Server {
	s := &Server{mocks: m, rules: rs, store: st, auth: a, mux: http.NewServeMux(), nowFn: time.Now}
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /rules", s.handleRules)
	s.mux.HandleFunc("POST /score/{id}", s.handleScore)
	s.mux.HandleFunc("GET /trajectories", s.handleTrajectories)
	s.mux.HandleFunc("GET /trajectories/{id}", s.handleTrajectoryPage)
	s.mux.HandleFunc("GET /results", s.handleResults)
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) requireIdentity(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	id, ok := s.auth.FromRequest(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "missing or invalid X-Auth-Token")
	}
	return id, ok
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireIdentity(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"versions": s.rules.Versions(),
		"latest":   s.rules.Latest(),
	})
}

func (s *Server) handleScore(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireIdentity(w, r)
	if !ok {
		return
	}
	t, found := s.mocks.Get(r.PathValue("id"))
	if !found {
		writeErr(w, http.StatusNotFound, "trajectory not found")
		return
	}
	if !id.CanScore(t.Owner) {
		writeErr(w, http.StatusForbidden, "not permitted to score this trajectory")
		return
	}
	rule, err := s.rules.Get(r.URL.Query().Get("rule_version"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	result := scoring.Score(t, rule, s.nowFn())
	if err := s.store.Append(result); err != nil {
		writeErr(w, http.StatusInternalServerError, "persist result: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

// trajectorySummary is the list-view shape with the latest verdict.
type trajectorySummary struct {
	ID            string `json:"id"`
	Owner         string `json:"owner"`
	Task          string `json:"task"`
	LatestVerdict string `json:"latest_verdict,omitempty"`
	LatestRule    string `json:"latest_rule_version,omitempty"`
	ResultCount   int    `json:"result_count"`
}

func (s *Server) handleTrajectories(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireIdentity(w, r)
	if !ok {
		return
	}
	var out []trajectorySummary
	for _, t := range s.mocks.List() {
		if !id.CanView(t.Owner) {
			continue
		}
		sum := trajectorySummary{ID: t.ID, Owner: t.Owner, Task: t.Task}
		results := s.store.Query(t.ID, "")
		sum.ResultCount = len(results)
		if len(results) > 0 {
			last := results[len(results)-1]
			sum.LatestVerdict = last.Verdict
			sum.LatestRule = last.RuleVersion
		}
		out = append(out, sum)
	}
	writeJSON(w, http.StatusOK, map[string]any{"trajectories": out})
}

// trajectoryPage is the per-trajectory detail page: mock events plus the
// full scoring history (old rule versions retained).
type trajectoryPage struct {
	Trajectory model.Trajectory   `json:"trajectory"`
	Results    []model.ScoreResult `json:"results"`
}

func (s *Server) handleTrajectoryPage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireIdentity(w, r)
	if !ok {
		return
	}
	t, found := s.mocks.Get(r.PathValue("id"))
	if !found {
		writeErr(w, http.StatusNotFound, "trajectory not found")
		return
	}
	if !id.CanView(t.Owner) {
		writeErr(w, http.StatusForbidden, "not permitted to view this trajectory")
		return
	}
	writeJSON(w, http.StatusOK, trajectoryPage{
		Trajectory: t,
		Results:    s.store.Query(t.ID, r.URL.Query().Get("rule_version")),
	})
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireIdentity(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	all := s.store.Query(q.Get("trajectory_id"), q.Get("rule_version"))
	var out []model.ScoreResult
	for _, res := range all {
		if id.CanView(res.Owner) {
			out = append(out, res)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}
