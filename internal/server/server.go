package server

import (
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"leakguard/internal/leak"
	"leakguard/internal/mock"
	"leakguard/internal/repair"
	"leakguard/internal/store"
)

// App holds the backend dependencies used by every HTTP handler.
type App struct {
	Detector *leak.Detector
	Model    *mock.Model
	Store    *store.Store
	Repair   *repair.Service
	Pages    *template.Template
}

// Routes registers every endpoint on the given mux.
func (a *App) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", a.handleHealth)
	mux.HandleFunc("GET /api/mock/samples", a.handleSamples)
	mux.HandleFunc("GET /api/reports", a.handleListReports)
	mux.HandleFunc("GET /api/reports/{id}", a.handleGetReport)
	mux.HandleFunc("POST /api/detect", a.handleDetect)
	mux.HandleFunc("POST /api/detect/sample/{id}", a.handleDetectSample)
	mux.HandleFunc("POST /api/repair/{reportID}", a.handleRepair)
	mux.HandleFunc("GET /api/snapshots", a.handleSnapshots)
	mux.HandleFunc("GET /api/config", a.handleConfig)
	mux.HandleFunc("GET /leaks", a.handleLeakList)
	mux.HandleFunc("GET /leaks/{id}", a.handleLeakPage)
	mux.HandleFunc("GET /", a.handleIndex)
}

func (a *App) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "at": time.Now().UTC().Format(time.RFC3339)})
}

func (a *App) handleSamples(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, mock.Samples)
}

type detectRequest struct {
	ID     string `json:"id"`
	Input  string `json:"input"`
	Output string `json:"output"`
}

func (a *App) handleDetect(w http.ResponseWriter, r *http.Request) {
	var req detectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Output) == "" {
		writeError(w, http.StatusBadRequest, "field 'output' is required")
		return
	}
	if req.ID == "" {
		req.ID = "report-" + time.Now().UTC().Format("20060102T150405.000000000")
	}
	report := a.Detector.Detect(req.ID, req.Input, req.Output)
	path, err := a.Store.SaveReport(report.ID, report)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("detect id=%s leak=%t findings=%d stored=%s", report.ID, report.Leak, len(report.Findings), path)
	w.Header().Set("Location", "/api/reports/"+report.ID)
	writeJSON(w, http.StatusCreated, report)
}

func (a *App) handleDetectSample(w http.ResponseWriter, r *http.Request) {
	sample, ok := findSample(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown sample id")
		return
	}
	report := a.Detector.Detect("report-"+sample.ID, sample.Input, sample.Output)
	if _, err := a.Store.SaveReport(report.ID, report); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, report)
}

func (a *App) handleRepair(w http.ResponseWriter, r *http.Request) {
	report, ok := a.loadReport(w, r.PathValue("reportID"))
	if !ok {
		return
	}
	if !report.Leak {
		writeError(w, http.StatusConflict, "report has no leak; nothing to remediate")
		return
	}
	sampleID := strings.TrimPrefix(report.ID, "report-")
	record, err := a.Repair.Remediate(report, sampleID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (a *App) handleListReports(w http.ResponseWriter, _ *http.Request) {
	names, err := a.Store.ListReports()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, names)
}

func (a *App) handleSnapshots(w http.ResponseWriter, _ *http.Request) {
	snapshots, err := a.Store.ListSnapshots()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snapshots)
}

func (a *App) handleConfig(w http.ResponseWriter, _ *http.Request) {
	config, err := a.Store.CurrentConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	masked := config
	masked.ToolKeys = map[string]string{}
	for name, key := range config.ToolKeys {
		if len(key) > 8 {
			masked.ToolKeys[name] = key[:4] + "..." + key[len(key)-4:]
		} else {
			masked.ToolKeys[name] = "********"
		}
	}
	writeJSON(w, http.StatusOK, masked)
}

func (a *App) loadReport(w http.ResponseWriter, id string) (leak.Report, bool) {
	var report leak.Report
	data, err := a.Store.ReadReport(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "report not found: "+id)
		return report, false
	}
	if err := json.Unmarshal(data, &report); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return report, false
	}
	return report, true
}

func findSample(id string) (mock.Sample, bool) {
	for _, sample := range mock.Samples {
		if sample.ID == id {
			return sample, true
		}
	}
	return mock.Sample{}, false
}

func sampleList() []mock.Sample { return mock.Samples }

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
