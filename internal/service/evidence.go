// Package service implements the citation versioning rules on top of the JSON
// store: pinned evidence resolution, source staleness, and mock regeneration.
package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/lsafjasf/20261205/internal/store"
)

// Generator is implemented by the local mock regeneration client.
type Generator interface {
	Regenerate(req RegenRequest) (RegenResult, error)
}

// RegenRequest is sent to the local mock generator for one affected sentence.
type RegenRequest struct {
	DocumentID string `json:"document_id"`
	SentenceID string `json:"sentence_id"`
	Text       string `json:"text"`
	// EvidenceHints maps citation ids to the latest evidence context the mock
	// should re-ground the regenerated sentence on.
	EvidenceHints []EvidenceHint `json:"evidence_hints"`
}

// EvidenceHint gives the mock the current (fresh) evidence for one citation.
type EvidenceHint struct {
	CitationID    string        `json:"citation_id"`
	SourceID      string        `json:"source_id"`
	SourceVersion int           `json:"source_version"`
	Locator       store.Locator `json:"locator"`
	Quote         string        `json:"quote"`
}

// RegenResult is the mock output for a regenerated sentence.
type RegenResult struct {
	Text      string           `json:"text"`
	Citations []store.Citation `json:"citations"`
	Evidence  []store.Evidence `json:"evidence"`
}

// Service holds the citation domain logic.
type Service struct {
	store     *store.Store
	generator Generator
}

// New constructs a Service.
func New(st *store.Store, gen Generator) *Service {
	return &Service{store: st, generator: gen}
}

// HashEvidence derives the content-addressed id for an evidence record. The id
// is deterministic for a given source version, locator and quote, so the same
// evidence snapshot always resolves to the same version.
func HashEvidence(ev store.Evidence) string {
	key := strings.Join([]string{
		ev.SourceID,
		fmt.Sprint(ev.SourceVersion),
		ev.Locator.AttachmentID,
		fmt.Sprint(ev.Locator.Page),
		fmt.Sprint(ev.Locator.Line),
		fmt.Sprint(ev.Locator.CharStart),
		fmt.Sprint(ev.Locator.CharEnd),
		ev.Quote,
	}, "|")
	sum := sha256.Sum256([]byte(key))
	return "ev_" + hex.EncodeToString(sum[:16])
}

// ResolveEvidence returns the exact evidence record a citation pins. This is
// the single resolution path shared by hover, expand and jump, guaranteeing
// they all point at the same evidence version.
func (s *Service) ResolveEvidence(cit store.Citation) (store.Evidence, store.Source, bool, error) {
	ev, err := s.store.GetEvidence(cit.EvidenceID)
	if err != nil {
		return store.Evidence{}, store.Source{}, false, err
	}
	src, err := s.store.GetSource(ev.SourceID)
	if err != nil {
		return store.Evidence{}, store.Source{}, false, err
	}
	return ev, src, cit.Stale || ev.SupersededBy != "", nil
}

// GetAttachment returns an attachment and its absolute on-disk path.
func (s *Service) GetAttachment(id string) (store.Attachment, string, error) {
	a, err := s.store.GetAttachment(id)
	if err != nil {
		return store.Attachment{}, "", err
	}
	return a, s.store.Dir() + "/" + a.File, nil
}

// SortedEvidence returns evidence records in stable id order (for copy text).
func sortedEvidence(evs []store.Evidence) []store.Evidence {
	sort.Slice(evs, func(i, j int) bool { return evs[i].ID < evs[j].ID })
	return evs
}
