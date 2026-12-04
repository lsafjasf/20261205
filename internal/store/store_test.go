package store

import (
	"testing"
	"time"
)

func TestPersistenceRoundTripAndStaleFlag(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.PutSource(Source{ID: "s1", Title: "T", Version: 1, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	loc := Locator{AttachmentID: "a1", Page: 1, Line: 1, CharStart: 0, CharEnd: 3}
	ev := Evidence{ID: "ev1", SourceID: "s1", SourceVersion: 1, Locator: loc, Quote: "q", CreatedAt: now}
	if err := st.PutEvidence(ev); err != nil {
		t.Fatal(err)
	}
	doc := Document{
		ID: "d1", Title: "D", CreatedAt: now, UpdatedAt: now,
		Sentences: []Sentence{{
			ID:        "se1",
			Text:      "t",
			Citations: []Citation{{ID: "c1", EvidenceID: "ev1"}},
		}},
	}
	if err := st.PutDocument(doc); err != nil {
		t.Fatal(err)
	}

	if _, err := st.MarkCitationsStale("s1"); err != nil {
		t.Fatal(err)
	}

	// Reopen from the same JSON files: stale state must be recovered.
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.GetDocument("d1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Sentences[0].Citations[0].Stale {
		t.Fatal("stale marker must survive reload from JSON files")
	}
	if src, _ := reopened.GetSource("s1"); src.ID != "s1" {
		t.Fatal("source must survive reload")
	}
	if gotEv, _ := reopened.GetEvidence("ev1"); gotEv.Quote != "q" {
		t.Fatal("evidence must survive reload")
	}
}
