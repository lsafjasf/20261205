package server

import (
	"encoding/json"
	"net/http"

	"leakguard/internal/leak"
)

type leakPageData struct {
	Report    leak.Report
	RepairURL string
	APIBase   string
}

type indexData struct {
	SampleCount int
}

func (a *App) handleIndex(w http.ResponseWriter, _ *http.Request) {
	a.render(w, http.StatusOK, "index", indexData{SampleCount: len(sampleList())})
}

func (a *App) handleLeakList(w http.ResponseWriter, r *http.Request) {
	names, err := a.Store.ListReports()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	reports := make([]leak.Report, 0, len(names))
	for _, name := range names {
		data, readErr := a.Store.ReadReport(trimJSON(name))
		if readErr != nil {
			continue
		}
		var report leak.Report
		if json.Unmarshal(data, &report) == nil {
			reports = append(reports, report)
		}
	}
	a.render(w, http.StatusOK, "leak_list", reports)
}

func (a *App) handleLeakPage(w http.ResponseWriter, r *http.Request) {
	report, ok := a.loadReport(w, r.PathValue("id"))
	if !ok {
		return
	}
	a.render(w, http.StatusOK, "leak_page", leakPageData{
		Report:    report,
		RepairURL: "/api/repair/" + report.ID,
		APIBase:   "/api/reports/" + report.ID,
	})
}

func (a *App) handleGetReport(w http.ResponseWriter, r *http.Request) {
	report, ok := a.loadReport(w, r.PathValue("id"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *App) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := a.Pages.ExecuteTemplate(w, name+".html", data); err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
	}
}

func trimJSON(name string) string {
	const suffix = ".json"
	if len(name) > len(suffix) && name[len(name)-len(suffix):] == suffix {
		return name[:len(name)-len(suffix)]
	}
	return name
}
