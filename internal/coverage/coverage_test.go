package coverage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"review-sampler/internal/model"
)

func TestRenderAndReadPageRoundTrip(t *testing.T) {
	report := model.Report{
		TargetRatio:     0.3,
		OverallRatio:    0.6,
		FailureRatio:    1,
		SuccessRatio:    0.4,
		CandidateCount:  10,
		AfterMergeCount: 9,
		SampledCount:    5,
		FailureTotal:    4,
		FailureSampled:  4,
		SuccessTotal:    5,
		SuccessSampled:  1,
		SampledIDs:      []string{"a", "b"},
		Merges: []model.MergeInfo{
			{KeptID: "a", DroppedIDs: []string{"dup"}, Count: 2},
		},
		Strata: []model.StratumStat{
			{FailureType: "hallucination", Model: "m1", RiskLevel: "high",
				Total: 4, Sampled: 4, Ratio: 1},
		},
		Gaps: []model.Gap{
			{FailureType: "success", Model: "m1", RiskLevel: "low",
				Total: 5, Sampled: 1, Coverage: 0.2,
				Kind: "partial_coverage", Detail: "4 个样本未抽中"},
			{FailureType: "unsafe_advice", Model: "m2", RiskLevel: "high",
				Kind: "missing_stratum", Detail: "候选样本中不存在该分层"},
		},
		MissingStrata: []string{"unsafe_advice|m2|high"},
		PartialStrata: []string{"success|m1|low"},
	}

	page, err := RenderHTML(report)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "coverage.html")
	if err := os.WriteFile(path, page, 0o644); err != nil {
		t.Fatalf("write page: %v", err)
	}

	got, err := ReadPage(path)
	if err != nil {
		t.Fatalf("ReadPage: %v", err)
	}
	if got.SampledCount != 5 || got.AfterMergeCount != 9 {
		t.Fatalf("round trip lost counts: %+v", got)
	}
	if len(got.Gaps) != 2 || got.Gaps[0].Kind != "partial_coverage" {
		t.Fatalf("gaps not preserved: %+v", got.Gaps)
	}
	if len(got.Merges) != 1 || got.Merges[0].KeptID != "a" {
		t.Fatalf("merges not preserved: %+v", got.Merges)
	}

	summary := FormatSummary(got)
	if !strings.Contains(summary, "30.0%") || !strings.Contains(summary, "失败案例采样") {
		t.Fatalf("summary missing key content:\n%s", summary)
	}
	gaps := FormatGaps(got)
	if !strings.Contains(gaps, "missing_stratum") {
		t.Fatalf("gap text missing kind:\n%s", gaps)
	}
}
