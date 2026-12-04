package server

import "net/http"

func (s *Server) handleFailures(w http.ResponseWriter, _ *http.Request) {
	records, err := s.Engine.FailureArchive().Load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, records)
}

func (s *Server) handleDedup(w http.ResponseWriter, _ *http.Request) {
	records, err := s.Engine.DedupArchive().Load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, records)
}
