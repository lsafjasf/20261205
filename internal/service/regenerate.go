package service

import (
	"errors"
	"fmt"

	"github.com/lsafjasf/20261205/internal/store"
)

// RegenerateSentence re-generates one affected sentence through the local mock
// generator, re-pinning every citation to the newest evidence version and
// clearing stale markers. The old evidence stays immutable and readable.
func (s *Service) RegenerateSentence(docID, sentenceID string) (store.Sentence, error) {
	doc, err := s.store.GetDocument(docID)
	if err != nil {
		return store.Sentence{}, err
	}
	var current store.Sentence
	for _, sen := range doc.Sentences {
		if sen.ID == sentenceID {
			current = sen
			break
		}
	}
	if current.ID == "" {
		return store.Sentence{}, fmt.Errorf("%w: sentence %q", store.ErrNotFound, sentenceID)
	}

	req := RegenRequest{
		DocumentID: docID,
		SentenceID: sentenceID,
		Text:       current.Text,
	}
	for _, cit := range current.Citations {
		ev, src, err := s.latestEvidence(cit.EvidenceID)
		if err != nil {
			return store.Sentence{}, err
		}
		req.EvidenceHints = append(req.EvidenceHints, EvidenceHint{
			CitationID:    cit.ID,
			SourceID:      src.ID,
			SourceVersion: ev.SourceVersion,
			Locator:       ev.Locator,
			Quote:         ev.Quote,
		})
	}

	result, err := s.generator.Regenerate(req)
	if err != nil {
		return store.Sentence{}, err
	}

	// Persist any new evidence the mock grounded on.
	evidenceByLocator := map[string]store.Evidence{}
	for _, ev := range result.Evidence {
		if ev.ID == "" {
			ev.ID = HashEvidence(ev)
			ev.Hash = ev.ID
		}
		evidenceByLocator[locatorKey(ev.Locator)] = ev
		if _, err := s.store.GetEvidence(ev.ID); errors.Is(err, store.ErrNotFound) {
			if err := s.store.PutEvidence(ev); err != nil {
				return store.Sentence{}, err
			}
		}
	}

	hintByCitation := map[string]EvidenceHint{}
	for _, hint := range req.EvidenceHints {
		hintByCitation[hint.CitationID] = hint
	}
	updated := store.Sentence{ID: sentenceID, Text: result.Text}
	for _, cit := range result.Citations {
		hint, ok := hintByCitation[cit.ID]
		if !ok {
			return store.Sentence{}, fmt.Errorf("mock returned unknown citation %q", cit.ID)
		}
		fresh, ok := evidenceByLocator[locatorKey(hint.Locator)]
		if !ok {
			fresh, err = s.latestEvidenceByLocator(hint)
			if err != nil {
				return store.Sentence{}, err
			}
		}
		updated.Citations = append(updated.Citations, store.Citation{
			ID:         cit.ID,
			EvidenceID: fresh.ID,
			Stale:      false,
		})
	}
	if len(updated.Citations) == 0 {
		// Fallback: re-pin existing citation ids onto their latest evidence.
		for _, hint := range req.EvidenceHints {
			fresh, err := s.latestEvidenceByLocator(hint)
			if err != nil {
				return store.Sentence{}, err
			}
			updated.Citations = append(updated.Citations, store.Citation{
				ID:         hint.CitationID,
				EvidenceID: fresh.ID,
				Stale:      false,
			})
		}
	}

	if err := s.store.UpdateSentence(docID, updated); err != nil {
		return store.Sentence{}, err
	}
	return updated, nil
}

// latestEvidence walks the SupersededBy chain to the current evidence record.
func (s *Service) latestEvidence(id string) (store.Evidence, store.Source, error) {
	ev, err := s.store.GetEvidence(id)
	if err != nil {
		return store.Evidence{}, store.Source{}, err
	}
	for ev.SupersededBy != "" {
		next, err := s.store.GetEvidence(ev.SupersededBy)
		if err != nil {
			break
		}
		ev = next
	}
	src, err := s.store.GetSource(ev.SourceID)
	if err != nil {
		return store.Evidence{}, store.Source{}, err
	}
	return ev, src, nil
}

func (s *Service) latestEvidenceByLocator(hint EvidenceHint) (store.Evidence, error) {
	for _, ev := range s.store.ListEvidence() {
		if ev.SourceID == hint.SourceID &&
			ev.SourceVersion == hint.SourceVersion &&
			locatorKey(ev.Locator) == locatorKey(hint.Locator) {
			return ev, nil
		}
	}
	return store.Evidence{}, fmt.Errorf("%w: fresh evidence for locator", store.ErrNotFound)
}

func locatorKey(l store.Locator) string {
	return fmt.Sprintf("%s#p%dl%dc%d-%d", l.AttachmentID, l.Page, l.Line, l.CharStart, l.CharEnd)
}
