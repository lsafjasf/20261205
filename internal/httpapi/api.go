// Package httpapi exposes the citation service over HTTP using only the Go
// standard library. The same ResolveEvidence path backs hover, expand and
// jump so they always target one pinned evidence version.
package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/lsafjasf/20261205/internal/service"
	"github.com/lsafjasf/20261205/internal/store"
)

//go:embed pages/*
var pagesFS embed.FS

// API wires the service to HTTP routes.
type API struct {
	svc *service.Service
	st  *store.Store
}

// New constructs an API handler.
func New(svc *service.Service, st *store.Store) *API {
	return &API{svc: svc, st: st}
}

// Handler registers all routes.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/documents/{id}", a.getDocument)
	mux.HandleFunc("GET /api/citations/{id}", a.getCitation)
	mux.HandleFunc("GET /api/evidence/{id}", a.getEvidence)
	mux.HandleFunc("POST /api/sources/{id}/refresh", a.refreshSource)
	mux.HandleFunc("POST /api/documents/{docID}/sentences/{sentenceID}/regenerate", a.regenerate)
	mux.HandleFunc("GET /api/documents/{id}/copy", a.copyText)
	mux.HandleFunc("GET /api/attachments/{id}", a.getAttachment)
	mux.HandleFunc("GET /api/health", a.health)

	// Server-rendered, readable surfaces for hover and back-jump.
	mux.HandleFunc("GET /", a.viewer)
	mux.HandleFunc("GET /hover/{citationID}", a.hoverPage)
	mux.HandleFunc("GET /back/{citationID}", a.backPage)
	mux.HandleFunc("GET /attachment/{id}", a.attachmentView)

	return logging(mux)
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) getDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := a.st.GetDocument(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// getCitation is the single resolution endpoint used by hover, expand and
// jump. It returns the pinned evidence plus source and staleness.
func (a *API) getCitation(w http.ResponseWriter, r *http.Request) {
	cit, err := a.findCitation(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	ev, src, stale, err := a.svc.ResolveEvidence(cit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"citation": cit,
		"evidence": ev,
		"source":   src,
		"stale":    stale,
		"links": map[string]string{
			"hover":      "/hover/" + cit.ID,
			"back":       "/back/" + cit.ID,
			"attachment": attachmentLink(ev.Locator),
		},
	})
}

func (a *API) getEvidence(w http.ResponseWriter, r *http.Request) {
	ev, err := a.st.GetEvidence(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (a *API) refreshSource(w http.ResponseWriter, r *http.Request) {
	var upd service.SourceUpdate
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	affected, err := a.svc.RefreshSource(r.PathValue("id"), upd)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source_id":          r.PathValue("id"),
		"affected_sentences": affected,
		"affected_count":     len(affected),
	})
}

func (a *API) regenerate(w http.ResponseWriter, r *http.Request) {
	updated, err := a.svc.RegenerateSentence(
		r.PathValue("docID"), r.PathValue("sentenceID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *API) copyText(w http.ResponseWriter, r *http.Request) {
	text, err := a.svc.CopyText(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Stable-Source-Ids", "preserved")
	_, _ = w.Write([]byte(text))
}

func (a *API) getAttachment(w http.ResponseWriter, r *http.Request) {
	att, abs, err := a.svc.GetAttachment(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", att.MediaType)
	http.ServeFile(w, r, abs)
}

// findCitation locates a citation by id across all documents.
func (a *API) findCitation(citationID string) (store.Citation, error) {
	for _, doc := range a.st.ListDocuments() {
		for _, sen := range doc.Sentences {
			for _, cit := range sen.Citations {
				if cit.ID == citationID {
					return cit, nil
				}
			}
		}
	}
	return store.Citation{}, errors.New("citation not found: " + citationID)
}

func attachmentLink(l store.Locator) string {
	var b strings.Builder
	b.WriteString("/attachment/" + l.AttachmentID)
	b.WriteString("?page=" + itoa(l.Page) + "&line=" + itoa(l.Line))
	b.WriteString("&start=" + itoa(l.CharStart) + "&end=" + itoa(l.CharEnd))
	return b.String()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if strings.Contains(err.Error(), "not found") {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
