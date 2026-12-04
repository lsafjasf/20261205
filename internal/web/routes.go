package web

import (
	"errors"
	"net/http"

	"promptmatrix/internal/matrix"
	"promptmatrix/internal/service"
)

func (s *Server) getMatrix(w http.ResponseWriter, r *http.Request) {
	m, report, err := s.svc.Snapshot()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matrix": m, "check": report})
}

func (s *Server) getCheck(w http.ResponseWriter, r *http.Request) {
	_, report, err := s.svc.Snapshot()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) putMatrix(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Template  matrix.Template   `json:"template"`
		Inputs    []matrix.InputSet `json:"inputs"`
		Languages []string          `json:"languages"`
		Models    []string          `json:"models"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	incoming := &matrix.Matrix{
		Template: body.Template, Inputs: body.Inputs,
		Languages: body.Languages, Models: body.Models,
	}
	version, m, err := s.svc.UpdateMatrix(actor(r), incoming)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "matrix": m})
}

func (s *Server) putExpected(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key      string `json:"key"`
		Expected string `json:"expected"`
	}
	if err := decode(r, &body); err != nil || body.Key == "" {
		writeError(w, http.StatusBadRequest, errors.New("key and expected are required"))
		return
	}
	version, err := s.svc.UpdateSample(actor(r), body.Key, body.Expected)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version})
}

func (s *Server) postConfirm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key  string `json:"key"`
		Note string `json:"note"`
	}
	if err := decode(r, &body); err != nil || body.Key == "" {
		writeError(w, http.StatusBadRequest, errors.New("key is required"))
		return
	}
	if err := s.svc.Confirm(actor(r), body.Key, body.Note); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "confirmed"})
}

func (s *Server) postRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Keys  []string `json:"keys"`
		Force bool     `json:"force"`
	}
	_ = decode(r, &body)
	m, summary, err := s.svc.Run(actor(r), body.Keys, body.Force, "run")
	if errors.Is(err, service.ErrBlocking) {
		writeJSON(w, http.StatusConflict, map[string]any{"matrix": m, "summary": summary})
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matrix": m, "summary": summary})
}

func (s *Server) postRerunAffected(w http.ResponseWriter, r *http.Request) {
	m, summary, err := s.svc.RerunAffected(actor(r))
	if errors.Is(err, service.ErrBlocking) {
		writeJSON(w, http.StatusConflict, map[string]any{"matrix": m, "summary": summary})
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matrix": m, "summary": summary})
}

func (s *Server) getVersions(w http.ResponseWriter, r *http.Request) {
	versions, err := s.svc.Versions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (s *Server) postRollback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int `json:"version"`
	}
	if err := decode(r, &body); err != nil || body.Version <= 0 {
		writeError(w, http.StatusBadRequest, errors.New("positive version is required"))
		return
	}
	newVersion, err := s.svc.Rollback(actor(r), body.Version)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": newVersion})
}

func (s *Server) postExport(w http.ResponseWriter, r *http.Request) {
	manifest, path, err := s.svc.ExportPackage(actor(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"manifest": manifest, "path": path})
}

func (s *Server) getAudit(w http.ResponseWriter, r *http.Request) {
	events, err := s.svc.AuditTrail()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}
