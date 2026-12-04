// Package server serves the readable conversation page and the SSE stream.
package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"net/http"

	"multimodalchat/internal/engine"
)

//go:embed templates/*.html templates/*.js
var templatesFS embed.FS

// Server holds the HTTP handlers over one engine.
type Server struct {
	Engine *engine.Engine
}

// New builds the mux with Go 1.24 standard-library method-aware patterns.
func New(eng *engine.Engine) http.Handler {
	s := &Server{Engine: eng}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleConversation)
	mux.HandleFunc("GET /app.js", s.handleAppJS)
	mux.HandleFunc("GET /api/messages", s.handleMessages)
	mux.HandleFunc("GET /api/stream", s.handleStream)
	mux.HandleFunc("POST /api/messages/{id}/retry", s.handleRetry)
	mux.HandleFunc("GET /api/archives/failures", s.handleFailures)
	mux.HandleFunc("GET /api/archives/dedup", s.handleDedup)
	return mux
}

func (s *Server) handleAppJS(w http.ResponseWriter, _ *http.Request) {
	raw, err := templatesFS.ReadFile("templates/app.js")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(raw)
}

func (s *Server) handleConversation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	raw, err := templatesFS.ReadFile("templates/conversation.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(raw)
}

func (s *Server) handleMessages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.Engine.Views())
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	msgID := r.PathValue("id")
	report, err := s.Engine.Retry(r.Context(), msgID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, report)
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	events := s.Engine.Stream().Subscribe(ctx)

	fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()
	for event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			continue
		}
		fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", event.Seq, event.Kind, data)
		flusher.Flush()
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}
