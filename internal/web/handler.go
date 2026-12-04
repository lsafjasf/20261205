// Package web exposes the scenario matrix over an HTTP JSON API and serves
// the single-page matrix editor.
package web

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"

	"promptmatrix/internal/service"
)

//go:embed static
var staticFS embed.FS

// Server holds the HTTP handlers and their dependencies.
type Server struct {
	svc *service.Service
}

// New wires the routes onto the given service.
func New(svc *service.Service) http.Handler {
	s := &Server{svc: svc}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/matrix", s.getMatrix)
	mux.HandleFunc("GET /api/check", s.getCheck)
	mux.HandleFunc("PUT /api/matrix", s.putMatrix)
	mux.HandleFunc("PUT /api/results/expected", s.putExpected)
	mux.HandleFunc("POST /api/results/confirm", s.postConfirm)
	mux.HandleFunc("POST /api/run", s.postRun)
	mux.HandleFunc("POST /api/rerun-affected", s.postRerunAffected)
	mux.HandleFunc("GET /api/versions", s.getVersions)
	mux.HandleFunc("POST /api/rollback", s.postRollback)
	mux.HandleFunc("POST /api/export", s.postExport)
	mux.HandleFunc("GET /api/audit", s.getAudit)

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(sub))
	return logging(mux)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func actor(r *http.Request) string {
	if a := r.Header.Get("X-Actor"); a != "" {
		return a
	}
	return "anonymous"
}

// logging is a request hook reserved for access logging; kept as a wrapper so
// middleware can be added without touching the route table.
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}
