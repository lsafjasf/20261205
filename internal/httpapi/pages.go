package httpapi

import (
	"errors"
	"html/template"
	"net/http"

	"github.com/lsafjasf/20261205/internal/store"
)

var templates = template.Must(template.New("").ParseFS(pagesFS,
	"pages/viewer.html", "pages/hover.html", "pages/back.html", "pages/attachment.html"))

type citationContext struct {
	Citation   store.Citation
	Evidence   store.Evidence
	Source     store.Source
	Stale      bool
	Attachment store.Attachment
	DocID      string
	SentenceID string
}

type viewDoc struct {
	Doc       store.Document
	Sentences []viewSentence
}

type viewSentence struct {
	Sentence store.Sentence
	Marks    []viewMark
}

type viewMark struct {
	Citation store.Citation
	Stale    bool
}

func (a *API) loadCitationContext(citationID string) (citationContext, error) {
	var cc citationContext
	for _, doc := range a.st.ListDocuments() {
		for _, sen := range doc.Sentences {
			for _, cit := range sen.Citations {
				if cit.ID != citationID {
					continue
				}
				ev, src, stale, err := a.svc.ResolveEvidence(cit)
				if err != nil {
					return cc, err
				}
				att, err := a.st.GetAttachment(ev.Locator.AttachmentID)
				if err != nil {
					return cc, err
				}
				return citationContext{
					Citation: cit, Evidence: ev, Source: src, Stale: stale,
					Attachment: att, DocID: doc.ID, SentenceID: sen.ID,
				}, nil
			}
		}
	}
	return cc, errors.New("citation not found: " + citationID)
}

// viewer renders the generated document with inline citation markers.
func (a *API) viewer(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	docs := a.st.ListDocuments()
	var rendered []viewDoc
	for _, doc := range docs {
		vd := viewDoc{Doc: doc}
		for _, sen := range doc.Sentences {
			vs := viewSentence{Sentence: sen}
			for _, cit := range sen.Citations {
				_, _, stale, err := a.svc.ResolveEvidence(cit)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				vs.Marks = append(vs.Marks, viewMark{Citation: cit, Stale: stale})
			}
			vd.Sentences = append(vd.Sentences, vs)
		}
		rendered = append(rendered, vd)
	}
	renderTemplate(w, "viewer.html", map[string]any{"Docs": rendered})
}

// hoverPage is the readable hover card target for a citation.
func (a *API) hoverPage(w http.ResponseWriter, r *http.Request) {
	cc, err := a.loadCitationContext(r.PathValue("citationID"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	renderTemplate(w, "hover.html", cc)
}

// backPage is the back-jump landing page that resolves the same pinned
// evidence and offers a precise jump back to the attachment location.
func (a *API) backPage(w http.ResponseWriter, r *http.Request) {
	cc, err := a.loadCitationContext(r.PathValue("citationID"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	renderTemplate(w, "back.html", cc)
}

// attachmentView serves a readable attachment page with the exact locator
// (page/line/char range) highlighted for precise positioning.
func (a *API) attachmentView(w http.ResponseWriter, r *http.Request) {
	att, abs, err := a.svc.GetAttachment(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	content, err := readFileLimited(abs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	renderTemplate(w, "attachment.html", map[string]any{
		"Attachment": att,
		"Content":    string(content),
		"Page":       atoi(r.URL.Query().Get("page")),
		"Line":       atoi(r.URL.Query().Get("line")),
		"Start":      atoi(r.URL.Query().Get("start")),
		"End":        atoi(r.URL.Query().Get("end")),
	})
}

func renderTemplate(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
