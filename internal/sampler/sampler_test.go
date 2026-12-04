package sampler

import (
	"testing"

	"review-sampler/internal/model"
)

func sample(id, modelName, failure, risk string, success bool) model.Sample {
	s := model.Sample{
		ID:          id,
		Prompt:      "p-" + id,
		Output:      "o-" + id,
		Model:       modelName,
		FailureType: failure,
		RiskLevel:   risk,
		Success:     success,
	}
	s.Fingerprint = Fingerprint(s)
	return s
}

func TestMergeDedup(t *testing.T) {
	a := sample("a", "m1", "hallucination", "high", false)
	b := a
	b.ID = "b"
	c := sample("c", "m1", "hallucination", "low", false)

	merged, infos := MergeDedup([]model.Sample{a, b, c})
	if len(merged) != 2 {
		t.Fatalf("expected 2 unique samples, got %d", len(merged))
	}
	if len(infos) != 1 || infos[0].KeptID != "a" {
		t.Fatalf("unexpected merge info: %+v", infos)
	}
	if len(merged[0].MergedIDs) != 1 || merged[0].MergedIDs[0] != "b" {
		t.Fatalf("dropped ids not recorded: %+v", merged[0].MergedIDs)
	}
}

func TestQuotaGuaranteesFailureCoverage(t *testing.T) {
	if got := quota(4, 0.3, true); got != 1 {
		t.Fatalf("failure quota = %d, want 1", got)
	}
	if got := quota(10, 0.3, false); got != 3 {
		t.Fatalf("quota = %d, want 3", got)
	}
	if got := quota(1, 0.3, false); got != 1 {
		t.Fatalf("non-empty stratum quota = %d, want 1", got)
	}
	if got := quota(0, 0.3, true); got != 0 {
		t.Fatalf("empty stratum quota = %d, want 0", got)
	}
}

func TestSelectIsStratifiedAndDeterministic(t *testing.T) {
	candidates := []model.Sample{
		sample("f1", "m1", "hallucination", "high", false),
		sample("f2", "m1", "hallucination", "high", false),
		sample("f3", "m1", "hallucination", "high", false),
		sample("f4", "m2", "unsafe_advice", "high", false),
		sample("s1", "m1", "", "low", true),
	}

	first, _, r1 := Select(candidates, 0.3, 7)
	second, _, r2 := Select(candidates, 0.3, 7)
	if len(first) != len(second) {
		t.Fatal("sampled count differs across runs")
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("selection not deterministic: %v vs %v", first, second)
		}
	}

	if r1.FailureSampled != 2 {
		t.Fatalf("failure sampled = %d, want 2 (one per failure stratum)",
			r1.FailureSampled)
	}
	if r1.SuccessSampled != 1 {
		t.Fatalf("success sampled = %d, want 1", r1.SuccessSampled)
	}
	if r1.OverallRatio <= 0 || r1.OverallRatio > 1 {
		t.Fatalf("invalid overall ratio: %v", r1.OverallRatio)
	}
	if len(r1.Gaps) == 0 {
		t.Fatal("expected coverage gaps for partially sampled strata")
	}

	// 不同种子应至少有一次产生不同的层内选择。
	_, _, r3 := Select(candidates, 0.3, 99)
	if r2.Seed == r3.Seed {
		t.Fatal("seed not propagated to report")
	}
}

func TestSelectRecordsMissingStratum(t *testing.T) {
	candidates := []model.Sample{
		sample("f1", "m1", "hallucination", "high", false),
		sample("f2", "m2", "hallucination", "low", false),
	}
	_, _, report := Select(candidates, 0.5, 1)
	found := false
	for _, key := range report.MissingStrata {
		if key == "hallucination|m1|low" || key == "hallucination|m2|high" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected cross-evidence missing strata, got %v",
			report.MissingStrata)
	}
}
