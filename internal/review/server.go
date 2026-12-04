package review

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"
)

// Server 复核队列 HTTP 服务。
type Server struct {
	queue        *Queue
	retryReasons *RetryReasons
	fixes        []FixConfig
	suggestions  []Suggestion
	mux          *http.ServeMux
}

func NewServer(q *Queue, rr *RetryReasons, fixes []FixConfig, ss []Suggestion) *Server {
	s := &Server{queue: q, retryReasons: rr, fixes: fixes, suggestions: ss, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /", s.handlePage)
	s.mux.HandleFunc("GET /api/queue", s.handleQueue)
	s.mux.HandleFunc("POST /api/notify", s.handleNotify)
	s.mux.HandleFunc("POST /api/items/{id}/action", s.handleAction)
	s.mux.HandleFunc("GET /api/items/{id}/suggestion", s.handleSuggestion)
	s.mux.HandleFunc("POST /api/fixes/{id}/apply", s.handleApplyFix)
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *Server) handleQueue(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.queue.Result())
}

func (s *Server) handleNotify(w http.ResponseWriter, r *http.Request) {
	var n Notification
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	item, created, err := s.queue.Ingest(&n)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	writeJSON(w, code, map[string]any{"item": item, "created": created})
}

type actionRequest struct {
	Action ActionType `json:"action"`
	Reason string     `json:"reason"`
	Actor  string     `json:"actor"`
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	var req actionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("处置必须填写原因"))
		return
	}
	if req.Action == ActionRetry && s.retryReasons != nil && !s.reasonAllowed(req.Reason) {
		writeErr(w, http.StatusBadRequest, errors.New("重试原因不在 config/retry_reasons.json 允许列表内"))
		return
	}
	item, err := s.queue.Act(r.PathValue("id"), req.Action, req.Reason, req.Actor)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": item})
}

func (s *Server) reasonAllowed(reason string) bool {
	for _, allowed := range s.retryReasons.Reasons {
		if allowed == reason {
			return true
		}
	}
	return false
}

func (s *Server) handleSuggestion(w http.ResponseWriter, r *http.Request) {
	res := s.queue.Result()
	for _, g := range res.Groups {
		for _, item := range g.Items {
			if item.ID == r.PathValue("id") {
				advice, ok := SuggestFor(item, s.suggestions)
				if !ok {
					writeErr(w, http.StatusNotFound, errors.New("本地 mock 中无匹配恢复建议"))
					return
				}
				writeJSON(w, http.StatusOK, map[string]string{"item_id": item.ID, "advice": advice})
				return
			}
		}
	}
	writeErr(w, http.StatusNotFound, errors.New("复核项不存在"))
}

func (s *Server) handleApplyFix(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, cfg := range s.fixes {
		if cfg.ID == id {
			affected, err := s.queue.ApplyFix(cfg)
			if err != nil {
				writeErr(w, http.StatusNotFound, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"fix_id": id, "rerun": affected})
			return
		}
	}
	writeErr(w, http.StatusNotFound, errors.New("修复配置不存在"))
}

var pageTmpl = template.Must(template.New("page").Parse(pageHTML))

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTmpl.Execute(w, s.queue.Result())
}
