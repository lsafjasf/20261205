package content

import "testing"

func TestSignatureStableAndSensitive(t *testing.T) {
	p1 := Paragraph{ID: "p1", Text: "文本", Citations: []Citation{{CitationID: "c2"}, {CitationID: "c1"}}}
	p2 := Paragraph{ID: "p1", Text: "文本", Citations: []Citation{{CitationID: "c1"}, {CitationID: "c2"}}}
	if Signature(p1) != Signature(p2) {
		t.Error("citation order must not change the signature")
	}

	p3 := p1
	p3.Citations = append(p3.Citations, Citation{CitationID: "c3"})
	if Signature(p1) == Signature(p3) {
		t.Error("adding a citation must change the signature")
	}

	p4 := p1
	p4.Text = "不同文本"
	if Signature(p1) == Signature(p4) {
		t.Error("changing text must change the signature")
	}
}

func TestDraftMapAndOrder(t *testing.T) {
	draft := MockEditorADraft()
	if len(draft.Map()) != len(draft.Paragraphs) {
		t.Fatal("map size mismatch")
	}
	if got := draft.OrderedIDs(); len(got) != 5 || got[0] != "p1" {
		t.Fatalf("ordered ids = %v", got)
	}
	if MockEditorBDraft().OrderedIDs()[5] != "p6" {
		t.Fatal("editor B mock should add p6 last")
	}
}
