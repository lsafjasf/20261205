package main

import (
	"encoding/json"
	"html/template"
	"net/http"
)

// Server 误报分析 HTTP 服务（仅标准库）。
type Server struct {
	store *Store
	tmpl  *template.Template
	mux   *http.ServeMux
}

func NewServer(store *Store) (*Server, error) {
	tmpl, err := template.New("analysis").Funcs(template.FuncMap{
		"categoryName": categoryName,
		"statusName":   statusName,
	}).Parse(analysisPage)
	if err != nil {
		return nil, err
	}
	s := &Server{store: store, tmpl: tmpl, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /", s.handleAnalysisPage)
	s.mux.HandleFunc("GET /api/cases", s.handleListCases)
	s.mux.HandleFunc("POST /api/cases/{id}/context", s.handleAddContext)
	s.mux.HandleFunc("POST /api/cases/{id}/review", s.handleReview)
	s.mux.HandleFunc("GET /api/rules", s.handleRules)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func categoryName(c Category) string {
	switch c {
	case CategoryRealViolation:
		return "真实违规"
	case CategoryContextMisunderstanding:
		return "上下文误解"
	case CategoryRuleConflict:
		return "规则冲突"
	}
	return string(c)
}

func statusName(st CaseStatus) string {
	switch st {
	case StatusPending:
		return "待复核"
	case StatusReviewed:
		return "复核通过"
	case StatusConfirmed:
		return "确认违规"
	}
	return string(st)
}

// handleAnalysisPage 误报分析页：按三类分组展示，可读取。
func (s *Server) handleAnalysisPage(w http.ResponseWriter, r *http.Request) {
	cases := s.store.Snapshot()
	groups := map[Category][]FalsePositiveCase{
		CategoryRealViolation:           {},
		CategoryContextMisunderstanding: {},
		CategoryRuleConflict:            {},
	}
	for _, c := range cases {
		groups[c.Category] = append(groups[c.Category], c)
	}
	rules, exceptions := s.store.RulesSnapshot()
	data := map[string]any{
		"RealViolations":    groups[CategoryRealViolation],
		"Misunderstandings": groups[CategoryContextMisunderstanding],
		"RuleConflicts":     groups[CategoryRuleConflict],
		"Rules":             rules,
		"Exceptions":        exceptions,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.tmpl.Execute(w, data)
}

func (s *Server) handleListCases(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	rules, exceptions := s.store.RulesSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"rules": rules, "exceptions": exceptions,
	})
}

// handleAddContext 补充上下文：只记录，不恢复内容。
func (s *Server) handleAddContext(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Author string `json:"author"`
		Text   string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体非法"})
		return
	}
	if err := s.store.AddContext(r.PathValue("id"), req.Author, req.Text); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"message": "上下文已记录；补充上下文不会直接恢复内容，需等待复核",
	})
}

// handleReview 提交复核；通过后按分类更新规则或例外。
func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reviewer string   `json:"reviewer"`
		Category Category `json:"category"`
		Approved bool     `json:"approved"`
		Note     string   `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体非法"})
		return
	}
	if err := s.store.Review(r.PathValue("id"), req.Reviewer, req.Category, req.Approved, req.Note); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "复核记录已保存"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
