// Package mockserver hosts a local mock that serves the original
// model version records over HTTP. Standard library only.
package mockserver

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"sessionexport/internal/session"
)

// DefaultModels is the mock's "database" of original model versions.
var DefaultModels = []session.ModelVersion{
	{ID: "mv-gpt4o-2026", Name: "gpt-4o", Version: "2026-05-13", Provider: "openai",
		InternalEndpoint: "http://10.20.0.11:8080/v1/chat"},
	{ID: "mv-claude-4-5", Name: "claude-sonnet-4.5", Version: "2026-09-29", Provider: "anthropic",
		InternalEndpoint: "http://10.20.0.12:8080/v1/messages"},
	{ID: "mv-local-llama", Name: "llama-4-scout", Version: "2026-11-01", Provider: "local",
		InternalEndpoint: "http://10.20.0.13:8080/v1/completions"},
}

// Server is a local HTTP mock exposing GET /v1/models and /v1/models/{id}.
type Server struct {
	models map[string]session.ModelVersion
	ln     net.Listener
	mux    *http.ServeMux
}

// New starts a mock server on 127.0.0.1 with an ephemeral port.
func New(models []session.ModelVersion) (*Server, error) {
	s := &Server{models: map[string]session.ModelVersion{}, mux: http.NewServeMux()}
	for _, m := range models {
		s.models[m.ID] = m
	}
	s.mux.HandleFunc("GET /v1/models", s.handleList)
	s.mux.HandleFunc("GET /v1/models/{id}", s.handleGet)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s.ln = ln
	go func() { _ = http.Serve(ln, s.mux) }()
	return s, nil
}

// URL is the base URL of the running mock, e.g. http://127.0.0.1:43210.
func (s *Server) URL() string { return "http://" + s.ln.Addr().String() }

// Close shuts the mock down.
func (s *Server) Close() { _ = s.ln.Close() }

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	out := make([]session.ModelVersion, 0, len(s.models))
	for _, m := range s.models {
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, ok := s.models[id]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "model version not found: " + id})
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// IsMockURL reports whether raw points at a loopback address, guarding
// the exporter against accidentally fetching "original" records from a
// non-local source.
func IsMockURL(raw string) bool {
	return strings.HasPrefix(raw, "http://127.0.0.1") ||
		strings.HasPrefix(raw, "http://localhost") ||
		strings.HasPrefix(raw, "http://[::1]")
}
