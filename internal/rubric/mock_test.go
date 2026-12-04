package rubric

import (
	"strings"
	"testing"

	"revieweditor/internal/model"
)

func TestGenerateCandidateStructureAndBinding(t *testing.T) {
	samples := []model.Sample{
		{ID: "p1", Kind: "positive", Content: "正样例一"},
		{ID: "p2", Kind: "positive", Content: "正样例二"},
		{ID: "n1", Kind: "negative", Content: "反样例一"},
		{ID: "n2", Kind: "negative", Content: "反样例二"},
	}
	c := GenerateCandidate("评估客服回复质量", samples)

	if c.GeneratedBy != "local-mock" {
		t.Errorf("generator = %q, want local-mock", c.GeneratedBy)
	}
	if len(c.Dimensions) != 3 {
		t.Fatalf("dimensions = %d, want 3", len(c.Dimensions))
	}
	for _, dim := range c.Dimensions {
		if len(dim.Levels) != 4 {
			t.Fatalf("dimension %s has %d levels, want 4", dim.ID, len(dim.Levels))
		}
		for _, lvl := range dim.Levels {
			if lvl.Description == "" || lvl.Name == "" {
				t.Errorf("level %+v missing name or description", lvl)
			}
			if strings.Contains(lvl.Description, "%!") {
				t.Errorf("level description contains formatting artifact: %q", lvl.Description)
			}
			if !strings.Contains(lvl.Description, "评估客服回复质量") {
				t.Errorf("description should incorporate the task goal: %q", lvl.Description)
			}
			for _, sid := range lvl.Evidence {
				sm := model.Sample{}
				for _, candidate := range samples {
					if candidate.ID == sid {
						sm = candidate
					}
				}
				want := "negative"
				if lvl.Score >= 3 {
					want = "positive"
				}
				if sm.Kind != want {
					t.Errorf("level score %d bound %s sample %s, want %s",
						lvl.Score, sm.Kind, sid, want)
				}
			}
		}
	}

	// Determinism: same inputs yield the same dimension signatures.
	again := GenerateCandidate("评估客服回复质量", samples)
	if len(again.Dimensions) != len(c.Dimensions) {
		t.Fatal("candidate generation not deterministic")
	}
	for i := range c.Dimensions {
		if dimSignature(c.Dimensions[i]) != dimSignature(again.Dimensions[i]) {
			t.Fatalf("dimension %s differs across runs", c.Dimensions[i].ID)
		}
	}
}

func TestGenerateCandidateReportsUnboundSamples(t *testing.T) {
	// There are 3 dims x 2 high bands = 6 positive slots. Six negatives fill
	// the low bands, and a 7th positive cannot be placed, so it is unbound
	// while every band still receives evidence.
	samples := make([]model.Sample, 0, 7)
	for i := 1; i <= 7; i++ {
		samples = append(samples, model.Sample{
			ID: "pos-" + itoa(i), Kind: "positive",
		})
	}
	for i := 1; i <= 6; i++ {
		samples = append(samples, model.Sample{
			ID: "neg-" + itoa(i), Kind: "negative",
		})
	}
	c := GenerateCandidate("目标", samples)
	if len(c.UnboundSamples) != 1 {
		t.Fatalf("unbound = %v, want exactly one sample", c.UnboundSamples)
	}
	gotEvidence := 0
	for _, dim := range c.Dimensions {
		for _, lvl := range dim.Levels {
			gotEvidence += len(lvl.Evidence)
		}
	}
	if gotEvidence != 12 {
		t.Fatalf("every band needs evidence, got %d bindings", gotEvidence)
	}
}

func TestGenerateCandidateCoversEveryBand(t *testing.T) {
	samples := []model.Sample{
		{ID: "p1", Kind: "positive"}, {ID: "p2", Kind: "positive"},
		{ID: "n1", Kind: "negative"}, {ID: "n2", Kind: "negative"},
	}
	c := GenerateCandidate("目标", samples)
	for _, dim := range c.Dimensions {
		for _, lvl := range dim.Levels {
			if len(lvl.Evidence) == 0 {
				t.Fatalf("dimension %s level %d has no evidence", dim.ID, lvl.Score)
			}
		}
	}
	if len(c.UnboundSamples) != 0 {
		t.Fatalf("all samples should be bound, unbound=%v", c.UnboundSamples)
	}
}
