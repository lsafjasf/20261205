package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"content.safety/simulator/internal/model"
	"content.safety/simulator/internal/policy"
	"content.safety/simulator/internal/simulator"
	"content.safety/simulator/internal/snapshot"
)

type Server struct {
	service *simulator.Service
	samples []model.Sample
	old     policy.Policy
	new     policy.Policy
	assets  fs.FS
	mux     *http.ServeMux
}

func NewServer(
	service *simulator.Service,
	samples []model.Sample,
	oldPolicy policy.Policy,
	newPolicy policy.Policy,
	assets fs.FS,
) *Server {
	server := &Server{
		service: service,
		samples: samples,
		old:     oldPolicy,
		new:     newPolicy,
		assets:  assets,
		mux:     http.NewServeMux(),
	}
	server.routes(assets)
	return server
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes(assets fs.FS) {
	s.mux.HandleFunc("GET /{$}", s.index)
	s.mux.HandleFunc("GET /simulations/{id}", s.diffPage)
	s.mux.HandleFunc("GET /runs/{id}", s.diffPage)
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/samples", s.fixedSamples)
	s.mux.HandleFunc("GET /api/policies", s.policies)
	s.mux.HandleFunc("GET /api/simulations", s.listRuns)
	s.mux.HandleFunc("POST /api/simulations", s.createRun)
	s.mux.HandleFunc("GET /api/simulations/{id}", s.getRun)
	s.mux.HandleFunc("GET /api/simulations/{id}/diff", s.getDiff)
	s.mux.HandleFunc("POST /api/simulations/{id}/reviews", s.reviewChange)
	s.mux.HandleFunc("POST /api/simulations/{id}/release", s.releaseRun)
	if assets != nil {
		s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(assets))))
	}
}

type reviewRequest struct {
	SampleID       string `json:"sampleId"`
	LegacySampleID string `json:"sample_id"`
	Reviewer       string `json:"reviewer"`
	Note           string `json:"note"`
}

func (r reviewRequest) id() string {
	if r.SampleID != "" {
		return r.SampleID
	}
	return r.LegacySampleID
}

type releaseRequest struct {
	ReleasedBy       string `json:"releasedBy"`
	LegacyReleasedBy string `json:"released_by"`
}

func (r releaseRequest) by() string {
	if r.ReleasedBy != "" {
		return r.ReleasedBy
	}
	return r.LegacyReleasedBy
}

func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.service.Run()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "simulation_failed", err.Error(), nil)
		return
	}
	w.Header().Set("Location", "/api/simulations/"+run.ID+"/diff")
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) getDiff(w http.ResponseWriter, r *http.Request) {
	run, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, buildDiffResponse(run))
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.service.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) reviewChange(w http.ResponseWriter, r *http.Request) {
	var request reviewRequest
	if err := decodeOptionalJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	if strings.TrimSpace(request.id()) == "" {
		writeError(w, http.StatusBadRequest, "missing_sample_id", "sampleId is required", nil)
		return
	}
	run, err := s.service.Review(r.PathValue("id"), request.id(), request.Reviewer, request.Note)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, buildDiffResponse(run))
}

func (s *Server) releaseRun(w http.ResponseWriter, r *http.Request) {
	var request releaseRequest
	if err := decodeOptionalJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	run, err := s.service.Release(r.PathValue("id"), request.by())
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"runId":   run.ID,
		"status":  run.Release.Status,
		"release": run.Release,
	})
}

func (s *Server) fixedSamples(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"samples": s.samples})
}

type ruleView struct {
	Classification string  `json:"classification"`
	BlockAt        float64 `json:"blockAt"`
	HighRisk       bool    `json:"highRisk"`
}

func policyView(p policy.Policy) map[string]any {
	rules := make(map[string]ruleView, len(p.Rules))
	for raw, rule := range p.Rules {
		rules[raw] = ruleView{
			Classification: rule.Classification,
			BlockAt:        rule.BlockAt,
			HighRisk:       rule.HighRisk,
		}
	}
	return map[string]any{
		"version":     p.Ref.Version,
		"description": p.Ref.Description,
		"rules":       rules,
	}
}

func (s *Server) policies(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"old": policyView(s.old),
		"new": policyView(s.new),
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "classifier": "local-mock"})
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	s.serveAsset(w, r, "index.html")
}

func (s *Server) diffPage(w http.ResponseWriter, r *http.Request) {
	s.serveAsset(w, r, "diff.html")
}

func (s *Server) serveAsset(w http.ResponseWriter, r *http.Request, name string) {
	data, err := fs.ReadFile(s.assets, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, snapshot.ErrNotFound):
		writeError(w, http.StatusNotFound, "snapshot_not_found", err.Error(), nil)
	case errors.Is(err, simulator.ErrChangeNotFound):
		writeError(w, http.StatusNotFound, "change_not_found", err.Error(), nil)
	case errors.Is(err, simulator.ErrNotHighRisk):
		writeError(w, http.StatusConflict, "not_high_risk", err.Error(), nil)
	case errors.Is(err, simulator.ErrReleased):
		writeError(w, http.StatusConflict, "already_released", err.Error(), nil)
	default:
		var reviewErr *simulator.ReviewRequiredError
		if errors.As(err, &reviewErr) {
			writeError(w, http.StatusConflict, "high_risk_review_required",
				"review all high-risk changes before release", map[string]any{
					"unreviewedSampleIds": reviewErr.SampleIDs,
				})
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error(), nil)
	}
}

func decodeOptionalJSON(r *http.Request, target any) error {
	if r.Body == nil {
		return nil
	}
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("decode request: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

type errorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	Details any    `json:"details,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, message string, details any) {
	writeJSON(w, status, errorResponse{Error: message, Code: code, Details: details})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
