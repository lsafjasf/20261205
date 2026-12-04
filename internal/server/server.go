// Package server exposes the cross-device sync backend over net/http using
// only the Go 1.24 standard library.
package server

import (
	"net/http"

	"crossdevicesync/internal/mockplan"
	"crossdevicesync/internal/store"
)

// Server wires the JSON store and the local mock planner into HTTP routes.
type Server struct {
	store   *store.Store
	planner *mockplan.Planner
	mux     *http.ServeMux
}

// New builds the routed handler. The planner is intentionally not reachable
// from the sync API: unfinished model plans stay local to each device.
func New(st *store.Store, planner *mockplan.Planner) *Server {
	s := &Server{store: st, planner: planner, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /sessions", s.createSession)
	s.mux.HandleFunc("GET /sessions/{id}", s.getSession)
	s.mux.HandleFunc("POST /sessions/{id}/sync", s.syncSession)
	s.mux.HandleFunc("GET /sessions/{id}/conflicts", s.conflicts)
	s.mux.HandleFunc("POST /sessions/{id}/conflicts/{conflictId}/resolve", s.resolveConflict)
	s.mux.HandleFunc("GET /devices/{deviceId}", s.deviceState)
	s.mux.HandleFunc("GET /devices", s.allDevices)
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
}

// Handler exposes the routed mux.
func (s *Server) Handler() http.Handler {
	return s.mux
}
