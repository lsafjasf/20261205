// Package httpapi wires the audit domain services into the Go 1.24
// standard-library net/http server: JSON APIs and permission-gated
// HTML audit receipt pages.
package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"audit-export/internal/delete"
	"audit-export/internal/export"
	"audit-export/internal/mask"
	"audit-export/internal/policy"
	"audit-export/internal/store"
)

type principalContextKey struct{}

// Server holds the wired dependencies.
type Server struct {
	Store    *store.Store
	Masker   *mask.Masker
	Exporter *export.Creator
	Deleter  *delete.Service
	RBAC     *policy.RBAC
}

// Deps is the construction input for New.
type Deps struct {
	Store    *store.Store
	Masker   *mask.Masker
	Exporter *export.Creator
	Deleter  *delete.Service
	RBAC     *policy.RBAC
}

// New builds an HTTP Server with safe defaults.
func New(deps Deps) *Server {
	if deps.RBAC == nil {
		deps.RBAC = policy.NewRBAC(nil)
	}
	if deps.Masker == nil {
		deps.Masker = mask.New(mask.DefaultPolicy())
	}
	return &Server{
		Store:    deps.Store,
		Masker:   deps.Masker,
		Exporter: deps.Exporter,
		Deleter:  deps.Deleter,
		RBAC:     deps.RBAC,
	}
}

// Handler builds the routed handler with logging and recovery.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/health", s.health)

	mux.HandleFunc("GET /api/events", s.requireAPI(policy.PermView, s.listEvents))
	mux.HandleFunc("POST /api/events", s.requireAPI(policy.PermIngest, s.ingestEvents))

	mux.HandleFunc("GET /api/chains", s.requireAPI(policy.PermView, s.listChains))
	mux.HandleFunc("GET /api/chains/{traceID}", s.requireAPI(policy.PermView, s.getChain))
	mux.HandleFunc("GET /api/anomalies", s.requireAPI(policy.PermView, s.listAnomalies))

	mux.HandleFunc("POST /api/exports", s.requireAPI(policy.PermExport, s.createExport))
	mux.HandleFunc("GET /api/exports", s.requireAPI(policy.PermView, s.listExports))
	mux.HandleFunc("GET /api/receipts/{exportID}", s.requireAPI(policy.PermView, s.getReceipt))
	mux.HandleFunc("GET /api/exports/{exportID}/bundle", s.requireAPI(policy.PermView, s.getBundle))

	mux.HandleFunc("POST /api/deletions", s.requireAPI(policy.PermDelete, s.createDeletion))
	mux.HandleFunc("GET /api/deletions", s.requireAPI(policy.PermView, s.listDeletions))

	mux.HandleFunc("GET /audit", s.requirePage(policy.PermView, s.auditPage))
	mux.HandleFunc("GET /receipts/{exportID}", s.requirePage(policy.PermView, s.receiptPage))
	mux.HandleFunc("GET /", s.indexPage)

	return s.recoverer(s.requestLog(mux))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	wm := s.Store.Watermark()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"service":     "audit-export",
		"runtime":     "go1.24-stdlib",
		"time":        time.Now().UTC().Format(time.RFC3339),
		"event_count": wm.EventCount,
		"through_seq": wm.ThroughSeq,
	})
}

func withPrincipal(ctx context.Context, p policy.Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, p)
}

func principalFrom(ctx context.Context) policy.Principal {
	p, _ := ctx.Value(principalContextKey{}).(policy.Principal)
	return p
}

// requireAPI enforces a permission for JSON endpoints.
func (s *Server) requireAPI(perm string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal := s.RBAC.ResolveFromHeaders(r.Header.Get("Authorization"), r.Header.Get("X-Audit-Role"))
		if !principal.Authenticated() {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized",
				"missing credentials: use Authorization: Bearer <token> or X-Audit-Role: <role>")
			return
		}
		if !principal.Can(perm) {
			writeAPIError(w, http.StatusForbidden, "forbidden",
				fmt.Sprintf("role %q lacks permission %s", principal.Role, perm))
			return
		}
		h(w, r.WithContext(withPrincipal(r.Context(), principal)))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": code, "message": message})
}

func decodeJSON(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}

func (s *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), sw.status, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, rec)
				writeAPIError(w, http.StatusInternalServerError, "internal_error", "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
