package admission

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Server exposes the admission workflow over HTTP using only the
// standard library.
type Server struct {
	svc *Service
	mux *http.ServeMux
}

func NewServer(svc *Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /admission/{reviewID}", s.handleAdmission)
	s.mux.HandleFunc("POST /reviews", s.handleCreateReview)
	s.mux.HandleFunc("POST /reviews/{reviewID}/evaluate", s.handleEvaluate)
	s.mux.HandleFunc("POST /reviews/{reviewID}/close", s.handleClose)
	s.mux.HandleFunc("POST /reviews/{reviewID}/reopen", s.handleReopen)
	s.mux.HandleFunc("POST /reviews/{reviewID}/select", s.handleSelect)
	s.mux.HandleFunc("POST /suppliers", s.handleUpsertSupplier)
	s.mux.HandleFunc("POST /suppliers/{supplierID}/capabilities", s.handleUpdateCapabilities)
	s.mux.HandleFunc("POST /exceptions", s.handleAddException)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, ErrNotFound) {
		status = http.StatusNotFound
	}
	writeJSONResponse(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return false
	}
	return true
}

// handleAdmission serves the readable admission page for a review.
func (s *Server) handleAdmission(w http.ResponseWriter, r *http.Request) {
	view, err := s.svc.Admission(r.PathValue("reviewID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, view)
}

func (s *Server) handleCreateReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID           string       `json:"id"`
		Requirements Requirements `json:"requirements"`
		SupplierIDs  []string     `json:"supplierIds"`
	}
	if !decode(w, r, &body) {
		return
	}
	review, err := s.svc.CreateReview(body.ID, body.Requirements, body.SupplierIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusCreated, review)
}

func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	review, err := s.svc.Evaluate(r.PathValue("reviewID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, review)
}

func (s *Server) handleClose(w http.ResponseWriter, r *http.Request) {
	review, err := s.svc.Close(r.PathValue("reviewID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, review)
}

func (s *Server) handleReopen(w http.ResponseWriter, r *http.Request) {
	review, err := s.svc.Reopen(r.PathValue("reviewID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, review)
}

func (s *Server) handleSelect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SupplierID string `json:"supplierId"`
	}
	if !decode(w, r, &body) {
		return
	}
	sel, err := s.svc.Select(r.PathValue("reviewID"), body.SupplierID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, sel)
}

func (s *Server) handleUpsertSupplier(w http.ResponseWriter, r *http.Request) {
	var sup Supplier
	if !decode(w, r, &sup) {
		return
	}
	if err := s.svc.UpsertSupplier(sup); err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, sup)
}

func (s *Server) handleUpdateCapabilities(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Capabilities []string `json:"capabilities"`
	}
	if !decode(w, r, &body) {
		return
	}
	reopened, err := s.svc.UpdateCapabilities(r.PathValue("supplierID"), body.Capabilities)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{"reopenedReviews": reopened})
}

func (s *Server) handleAddException(w http.ResponseWriter, r *http.Request) {
	var e Exception
	if !decode(w, r, &e) {
		return
	}
	saved, err := s.svc.AddException(e)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONResponse(w, http.StatusCreated, saved)
}
