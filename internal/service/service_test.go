package service

import (
	"testing"
	"time"

	"github.com/lsafjasf/20261205/internal/store"
)

// fakeGenerator is an in-process stand-in for the local mock service.
type fakeGenerator struct {
	calls int
}

func (f *fakeGenerator) Regenerate(req RegenRequest) (RegenResult, error) {
	f.calls++
	res := RegenResult{Text: "regenerated: " + req.Text}
	for _, hint := range req.EvidenceHints {
		res.Citations = append(res.Citations, store.Citation{ID: hint.CitationID})
		res.Evidence = append(res.Evidence, store.Evidence{
			SourceID:      hint.SourceID,
			SourceVersion: hint.SourceVersion,
			Locator:       hint.Locator,
			Quote:         hint.Quote,
			CreatedAt:     time.Now().UTC(),
		})
	}
	return res, nil
}

func newTestService(t *testing.T) (*Service, *store.Store, *fakeGenerator) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	source := store.Source{ID: "src-1", Title: "S", Version: 1, UpdatedAt: now}
	if err := st.PutSource(source); err != nil {
		t.Fatal(err)
	}
	loc := store.Locator{AttachmentID: "att-1", Page: 1, Line: 2, CharStart: 0, CharEnd: 5}
	ev := store.Evidence{SourceID: "src-1", SourceVersion: 1, Locator: loc, Quote: "q1", CreatedAt: now}
	ev.ID = HashEvidence(ev)
	ev.Hash = ev.ID
	if err := st.PutEvidence(ev); err != nil {
		t.Fatal(err)
	}
	doc := store.Document{
		ID: "doc-1", Title: "D", CreatedAt: now, UpdatedAt: now,
		Sentences: []store.Sentence{{
			ID:        "sen-1",
			Text:      "generated sentence",
			Citations: []store.Citation{{ID: "cit-1", EvidenceID: ev.ID}},
		}},
	}
	if err := st.PutDocument(doc); err != nil {
		t.Fatal(err)
	}
	gen := &fakeGenerator{}
	return New(st, gen), st, gen
}

func TestHashEvidenceDeterministic(t *testing.T) {
	ev := store.Evidence{
		SourceID: "s", SourceVersion: 1,
		Locator: store.Locator{AttachmentID: "a", Line: 2, CharEnd: 5},
		Quote:   "q",
	}
	if HashEvidence(ev) != HashEvidence(ev) {
		t.Fatal("evidence hash must be deterministic for the same version snapshot")
	}
	other := ev
	other.SourceVersion = 2
	if HashEvidence(ev) == HashEvidence(other) {
		t.Fatal("different source versions must hash to different evidence ids")
	}
}

func TestRefreshMarksStaleAndKeepsOldReadable(t *testing.T) {
	svc, st, _ := newTestService(t)

	affected, err := svc.RefreshSource("src-1", SourceUpdate{NewQuotes: map[string]string{"att-1": "q2"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(affected) != 1 || affected[0].SentenceID != "sen-1" {
		t.Fatalf("unaffected result: %+v", affected)
	}

	// Citation stays pinned to the OLD evidence, now reported stale.
	cit := store.Citation{ID: "cit-1", EvidenceID: st.ListDocuments()[0].Sentences[0].Citations[0].EvidenceID}
	ev, _, stale, err := svc.ResolveEvidence(cit)
	if err != nil {
		t.Fatal(err)
	}
	if !stale {
		t.Fatal("citation must be stale after source refresh")
	}
	if ev.SourceVersion != 1 || ev.SupersededBy == "" {
		t.Fatalf("old evidence must remain readable and superseded, got %+v", ev)
	}

	// The new source version and successor evidence exist.
	src, _ := st.GetSource("src-1")
	if src.Version != 2 {
		t.Fatalf("source version = %d, want 2", src.Version)
	}
}

func TestRegenerateRepinsAndClearsStale(t *testing.T) {
	svc, st, gen := newTestService(t)
	if _, err := svc.RefreshSource("src-1", SourceUpdate{NewQuotes: map[string]string{"att-1": "q2"}}); err != nil {
		t.Fatal(err)
	}

	updated, err := svc.RegenerateSentence("doc-1", "sen-1")
	if err != nil {
		t.Fatal(err)
	}
	if gen.calls != 1 {
		t.Fatalf("mock generator calls = %d, want 1", gen.calls)
	}
	cit := updated.Citations[0]
	if cit.Stale {
		t.Fatal("regenerated citation must not be stale")
	}
	ev, err := st.GetEvidence(cit.EvidenceID)
	if err != nil {
		t.Fatal(err)
	}
	if ev.SourceVersion != 2 {
		t.Fatalf("regenerated citation must pin v2 evidence, got v%d", ev.SourceVersion)
	}

	// Hover/expand/jump resolution now reports the same fresh v2 record.
	_, _, stale, err := svc.ResolveEvidence(cit)
	if err != nil {
		t.Fatal(err)
	}
	if stale {
		t.Fatal("resolved citation must be fresh after regeneration")
	}
}

func TestCopyTextCarriesStableSourceID(t *testing.T) {
	svc, _, _ := newTestService(t)
	text, err := svc.CopyText("doc-1")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(text, "source=src-1 v1") {
		t.Fatalf("copy text missing stable source id/version:\n%s", text)
	}

	if _, err := svc.RefreshSource("src-1", SourceUpdate{}); err != nil {
		t.Fatal(err)
	}
	staleText, err := svc.CopyText("doc-1")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(staleText, "[STALE") {
		t.Fatalf("copy text must flag stale references:\n%s", staleText)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
