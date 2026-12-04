package web

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"time"

	"attachmentlifecycle/internal/lifecycle"
	"attachmentlifecycle/internal/model"
)

// Server exposes the lifecycle API and read-only pages.
type Server struct {
	svc *lifecycle.Service
	tpl *template.Template
	css template.CSS
}

// New constructs a server and parses the embedded templates.
func New(svc *lifecycle.Service) (*Server, error) {
	tpl, css, err := newTemplates()
	if err != nil {
		return nil, fmt.Errorf("load templates: %w", err)
	}
	return &Server{svc: svc, tpl: tpl, css: css}, nil
}

// Handler returns the complete HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handleIndexPage)
	mux.HandleFunc("GET /attachments", s.handleIndexPage)
	mux.HandleFunc("GET /attachments/{id}", s.handleLifecyclePage)
	mux.HandleFunc("GET /health", s.handleHealth)

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/attachments", s.handleListAttachments)
	mux.HandleFunc("POST /api/attachments", s.handleCreateAttachment)
	mux.HandleFunc("GET /api/attachments/{id}", s.handleGetAttachment)
	mux.HandleFunc("DELETE /api/attachments/{id}", s.handleDeleteAttachment)
	mux.HandleFunc("GET /api/attachments/{id}/replay", s.handleReplay)
	mux.HandleFunc("POST /api/attachments/{id}/complete", s.handleComplete)
	mux.HandleFunc("POST /api/attachments/{id}/parse", s.handleParse)
	mux.HandleFunc("POST /api/attachments/{id}/index", s.handleIndexAttachment)
	mux.HandleFunc("POST /api/attachments/{id}/references", s.handleAddReference)
	mux.HandleFunc("DELETE /api/attachments/{id}/references/{refID}", s.handleRemoveReference)
	mux.HandleFunc("POST /api/attachments/{id}/cleanup", s.handleCleanup)
	mux.HandleFunc("POST /api/attachments/{id}/cancel", s.handleCancel)
	mux.HandleFunc("GET /api/quota", s.handleQuota)
	mux.HandleFunc("GET /api/references", s.handleReferences)
	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleIndexPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/attachments" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.RenderList(w); err != nil {
		http.Error(w, "render lifecycle list: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleLifecyclePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.RenderLifecycle(w, r.PathValue("id"), time.Time{}); err != nil {
		if errors.Is(err, lifecycle.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "render lifecycle page: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"go":          "1.24",
		"stdlib_only": true,
		"quota":       s.svc.QuotaSummary(),
	})
}

type attachmentView struct {
	model.Attachment
	LiveReferenceCount int `json:"live_reference_count"`
}

func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	attachments := s.svc.ListAttachments()
	out := make([]attachmentView, 0, len(attachments))
	for _, att := range attachments {
		out = append(out, attachmentView{
			Attachment:         att,
			LiveReferenceCount: len(s.svc.LiveReferences(att.ID)),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"attachments": out,
		"quota":       s.svc.QuotaSummary(),
	})
}

type createRequest struct {
	OperationID   string `json:"operation_id"`
	Filename      string `json:"filename"`
	ContentType   string `json:"content_type"`
	Size          int64  `json:"size"`
	Content       string `json:"content"`
	ContentBase64 string `json:"content_base64"`
}

func (s *Server) handleCreateAttachment(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	var content []byte
	if req.ContentBase64 != "" {
		if req.Content != "" {
			writeError(w, http.StatusBadRequest, "use only one of content or content_base64")
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(req.ContentBase64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid content_base64")
			return
		}
		content = decoded
	} else if req.Content != "" {
		content = []byte(req.Content)
	}
	att, created, err := s.svc.CreateUpload(lifecycle.CreateInput{
		OperationID: req.OperationID,
		Filename:    req.Filename,
		ContentType: req.ContentType,
		Size:        req.Size,
		Content:     content,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{
		"attachment": att,
		"created":    created,
		"quota":      s.svc.QuotaSummary(),
	})
}

func (s *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	att, err := s.svc.GetAttachment(id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"attachment":      att,
		"live_references": s.svc.LiveReferences(id),
		"quota":           s.svc.QuotaSummary(),
	})
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	replay, err := s.svc.Replay(r.PathValue("id"), time.Time{})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, replay)
}

func (s *Server) handleComplete(w http.ResponseWriter, r *http.Request) {
	att, err := s.svc.CompleteUpload(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachment": att})
}

func (s *Server) handleParse(w http.ResponseWriter, r *http.Request) {
	att, err := s.svc.ParseAttachment(r.PathValue("id"))
	if err != nil {
		var parseFailure *lifecycle.ParseFailure
		if errors.As(err, &parseFailure) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error":      err.Error(),
				"attachment": att,
			})
			return
		}
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachment": att})
}

func (s *Server) handleIndexAttachment(w http.ResponseWriter, r *http.Request) {
	att, err := s.svc.IndexAttachment(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachment": att})
}

type referenceRequest struct {
	Kind     string `json:"kind"`
	SourceID string `json:"source_id"`
}

func (s *Server) handleAddReference(w http.ResponseWriter, r *http.Request) {
	var req referenceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ref, att, err := s.svc.AddReference(r.PathValue("id"), req.Kind, req.SourceID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reference":  ref,
		"attachment": att,
	})
}

func (s *Server) handleRemoveReference(w http.ResponseWriter, r *http.Request) {
	att, err := s.svc.RemoveReference(r.PathValue("id"), r.PathValue("refID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachment": att})
}

func (s *Server) handleCleanup(w http.ResponseWriter, r *http.Request) {
	result, err := s.svc.Cleanup(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if !result.Deleted {
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]any{
		"attachment": result.Attachment,
		"check":      result.Check,
		"deleted":    result.Deleted,
	})
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	result, err := s.svc.DeleteAttachment(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if !result.Deleted {
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]any{
		"attachment": result.Attachment,
		"check":      result.Check,
		"deleted":    result.Deleted,
	})
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	att, err := s.svc.CancelUpload(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"attachment": att,
		"quota":      s.svc.QuotaSummary(),
	})
}

func (s *Server) handleQuota(w http.ResponseWriter, r *http.Request) {
	q := s.svc.QuotaSummary()
	_, _, ledger := s.svc.Ledger()
	writeJSON(w, http.StatusOK, map[string]any{
		"limit_bytes":     q.LimitBytes,
		"used_bytes":      q.UsedBytes,
		"remaining_bytes": q.RemainingBytes,
		"records":         ledger,
	})
}

func (s *Server) handleReferences(w http.ResponseWriter, r *http.Request) {
	_, refs, _ := s.svc.Ledger()
	writeJSON(w, http.StatusOK, refs)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	if err := dec.Decode(&struct{}{}); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request body must contain one JSON object")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, lifecycle.ErrNotFound), errors.Is(err, lifecycle.ErrReferenceNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, lifecycle.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, lifecycle.ErrInvalidState):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, lifecycle.ErrQuotaExceeded):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
