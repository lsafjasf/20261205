package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"costattribution/internal/domain"
	"costattribution/internal/mockdata"
	"costattribution/internal/period"
	"costattribution/internal/recompute"
	"costattribution/internal/store"
	"costattribution/web"
)

type Server struct {
	Store  store.Store
	Runner *recompute.Runner
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handlePage)
	mux.HandleFunc("/analysis", s.handlePage)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/analysis", s.handleAnalysis)
	mux.HandleFunc("/api/rules", s.handleRules)
	mux.HandleFunc("/api/adjustments", s.handleAdjustments)
	mux.HandleFunc("/api/prices", s.handlePrices)
	mux.HandleFunc("/api/budgets", s.handleBudgets)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(web.FS))))
	mux.Handle("/mock/", http.StripPrefix("/mock", mockdata.Handler()))
	return mux
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/analysis" {
		http.NotFound(w, r)
		return
	}
	page, err := web.FS.ReadFile("analysis.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(page)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"data":   s.Store.Dir,
		"mock":   "/mock/v1/calls",
	})
}

func (s *Server) handleAnalysis(w http.ResponseWriter, r *http.Request) {
	data, inputs, err := s.Store.Inputs(time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	asOf, err := parseAsOf(r.URL.Query().Get("as_of"), data.Events.Events)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	from, to, err := rangeFromQuery(r.URL.Query(), &data.Events)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	inputs.AsOf = asOf
	analysis, err := s.Runner.Analyze(inputs, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if requested := r.URL.Query().Get("dimension"); requested != "" {
		analysis.Dimensions = filterDimensions(strings.Split(requested, ","))
	}
	writeJSON(w, http.StatusOK, analysis)
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.Load()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, data.Rules)
}

func (s *Server) handleAdjustments(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.Load()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, data.Adjustments)
}

func (s *Server) handlePrices(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.Load()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, data.Prices)
}

func (s *Server) handleBudgets(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.Load()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, data.Budgets)
}

func parseAsOf(value string, events []domain.Event) (time.Time, error) {
	if value == "" {
		latest := time.Time{}
		for _, event := range events {
			if event.Timestamp.After(latest) {
				latest = event.Timestamp
			}
		}
		p := period.Of(latest)
		return p.To, nil
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", value); err == nil {
		return t.Add(24 * time.Hour).UTC(), nil
	}
	return time.Time{}, fmt.Errorf("as_of must be RFC3339 or YYYY-MM-DD")
}

func rangeFromQuery(q url.Values, archive *domain.EventsArchive) (string, string, error) {
	from := q.Get("from")
	to := q.Get("to")
	if from != "" && to != "" {
		if _, err := period.Parse(from); err != nil {
			return "", "", err
		}
		if _, err := period.Parse(to); err != nil {
			return "", "", err
		}
		return from, to, nil
	}
	if len(archive.Events) == 0 {
		return "", "", errors.New("no events available")
	}
	minT, maxT := archive.Events[0].Timestamp, archive.Events[0].Timestamp
	for _, event := range archive.Events {
		if event.Timestamp.Before(minT) {
			minT = event.Timestamp
		}
		if event.Timestamp.After(maxT) {
			maxT = event.Timestamp
		}
	}
	if from == "" {
		from = period.Of(minT).Key
	}
	if to == "" {
		to = period.Of(maxT).Key
	}
	if _, err := period.Parse(from); err != nil {
		return "", "", err
	}
	if _, err := period.Parse(to); err != nil {
		return "", "", err
	}
	if from > to {
		return "", "", errors.New("from must not be after to")
	}
	return from, to, nil
}

func filterDimensions(requested []string) []string {
	allowed := map[string]bool{"feature": true, "team": true, "customer": true}
	var out []string
	for _, dim := range requested {
		dim = strings.TrimSpace(dim)
		if allowed[dim] {
			out = append(out, dim)
		}
	}
	if len(out) == 0 {
		return []string{"feature", "team", "customer"}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{
		"error":  http.StatusText(status),
		"detail": err.Error(),
	})
}
