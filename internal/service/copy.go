package service

import (
	"fmt"
	"strings"

	"github.com/lsafjasf/20261205/internal/store"
)

// CopyText renders a document as plain text suitable for clipboard use.
// Inline markers like [1] are paired with a reference list carrying the stable
// source id, the pinned evidence version and the precise locator, so the
// provenance survives being copied out of the application.
func (s *Service) CopyText(docID string) (string, error) {
	doc, err := s.store.GetDocument(docID)
	if err != nil {
		return "", err
	}

	var body strings.Builder
	type ref struct {
		cit   store.Citation
		ev    store.Evidence
		src   store.Source
		stale bool
	}
	var refs []ref
	indexByEvidence := map[string]int{}

	for _, sen := range doc.Sentences {
		line := sen.Text
		for _, cit := range sen.Citations {
			ev, src, stale, err := s.ResolveEvidence(cit)
			if err != nil {
				return "", err
			}
			idx, ok := indexByEvidence[ev.ID]
			if !ok {
				idx = len(refs) + 1
				indexByEvidence[ev.ID] = idx
				refs = append(refs, ref{cit: cit, ev: ev, src: src, stale: stale})
			}
			line += fmt.Sprintf(" [%d]", idx)
		}
		body.WriteString(line)
		body.WriteString("\n\n")
	}

	body.WriteString("--- References (stable source identifiers) ---\n")
	for i, r := range refs {
		l := r.ev.Locator
		staleMark := ""
		if r.stale {
			staleMark = " [STALE: source updated, regenerate to refresh]"
		}
		body.WriteString(fmt.Sprintf(
			"[%d] source=%s v%d evidence=%s attachment=%s page=%d line=%d chars=%d-%d%s\n",
			i+1, r.src.ID, r.ev.SourceVersion, r.ev.ID,
			l.AttachmentID, l.Page, l.Line, l.CharStart, l.CharEnd, staleMark,
		))
	}
	return strings.TrimRight(body.String(), "\n") + "\n", nil
}
