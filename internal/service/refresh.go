package service

import (
	"time"

	"github.com/lsafjasf/20261205/internal/store"
)

// SourceUpdate carries a new source revision. NewQuotes maps an attachment id
// to the excerpt text that replaced the old quote at the same locator.
type SourceUpdate struct {
	Title     string            `json:"title"`
	URI       string            `json:"uri"`
	NewQuotes map[string]string `json:"new_quotes"`
}

// AffectedSentence identifies a sentence whose citations went stale.
type AffectedSentence struct {
	DocumentID string `json:"document_id"`
	SentenceID string `json:"sentence_id"`
}

// RefreshSource records a new source version, builds successor evidence for
// every locator of the old version, marks old evidence superseded and flags
// all affected citations as stale. Everything is synced to the JSON files.
func (s *Service) RefreshSource(sourceID string, upd SourceUpdate) ([]AffectedSentence, error) {
	src, err := s.store.GetSource(sourceID)
	if err != nil {
		return nil, err
	}

	oldVersion := src.Version
	src.Version = oldVersion + 1
	src.UpdatedAt = time.Now().UTC()
	if upd.Title != "" {
		src.Title = upd.Title
	}
	if upd.URI != "" {
		src.URI = upd.URI
	}
	if err := s.store.PutSource(src); err != nil {
		return nil, err
	}

	// Build successor evidence for every record pinned to the old version.
	oldEvidence := s.evidenceForSourceVersion(sourceID, oldVersion)
	for _, old := range oldEvidence {
		quote := old.Quote
		if q, ok := upd.NewQuotes[old.Locator.AttachmentID]; ok && q != "" {
			quote = q
		}
		next := store.Evidence{
			SourceID:      sourceID,
			SourceVersion: src.Version,
			Locator:       old.Locator,
			Quote:         quote,
			CreatedAt:     time.Now().UTC(),
		}
		next.ID = HashEvidence(next)
		next.Hash = next.ID
		if err := s.store.PutEvidence(next); err != nil {
			return nil, err
		}
		if err := s.store.MarkEvidenceSuperseded(old.ID, next.ID); err != nil {
			return nil, err
		}
	}

	pairs, err := s.store.MarkCitationsStale(sourceID)
	if err != nil {
		return nil, err
	}
	out := make([]AffectedSentence, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, AffectedSentence{DocumentID: p[0], SentenceID: p[1]})
	}
	return out, nil
}

func (s *Service) evidenceForSourceVersion(sourceID string, version int) []store.Evidence {
	var out []store.Evidence
	for _, ev := range s.listEvidence() {
		if ev.SourceID == sourceID && ev.SourceVersion == version {
			out = append(out, ev)
		}
	}
	return sortedEvidence(out)
}

func (s *Service) listEvidence() []store.Evidence {
	return s.store.ListEvidence()
}
