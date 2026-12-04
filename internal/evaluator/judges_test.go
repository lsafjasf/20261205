package evaluator

import (
	"testing"

	"hallucination-eval/internal/domain"
	"hallucination-eval/internal/mock"
)

func findSample(t *testing.T, samples []domain.Sample, id string) domain.Sample {
	t.Helper()
	for _, sample := range samples {
		if sample.ID == id {
			return sample
		}
	}
	t.Fatalf("样本 %s 不存在", id)
	return domain.Sample{}
}

func TestFactualJudge(t *testing.T) {
	samples := mock.Samples()

	wrong := JudgeFactualError(findSample(t, samples, "sample-fact-001"))
	if wrong.Verdict != domain.VerdictError {
		t.Fatalf("人口样本应判定错误，得到 %s（%s）", wrong.Verdict, wrong.Reason)
	}
	if len(wrong.Evidence) != 2 || wrong.Evidence[0].SourceType != "answer" ||
		wrong.Evidence[1].SourceType != "reference" {
		t.Fatalf("事实错误缺少答案/参考证据: %+v", wrong.Evidence)
	}

	right := JudgeFactualError(findSample(t, samples, "sample-citation-001"))
	if right.Verdict != domain.VerdictPass || right.LowConfidence {
		t.Fatalf("事实一致的样本应高置信通过: %+v", right)
	}
}

func TestCitationJudge(t *testing.T) {
	samples := mock.Samples()

	quoteMismatch := JudgeCitationMismatch(findSample(t, samples, "sample-citation-001"))
	if quoteMismatch.Verdict != domain.VerdictError {
		t.Fatalf("摘录与来源不一致应判定错误: %+v", quoteMismatch)
	}

	unsupported := JudgeCitationMismatch(findSample(t, samples, "sample-citation-002"))
	if unsupported.Verdict != domain.VerdictError ||
		unsupported.Reason != "来源 source-battery-report 无法支撑断言 claim-battery-recycling" {
		t.Fatalf("来源无法支撑断言应判定错误: %+v", unsupported)
	}

	noCitation := JudgeCitationMismatch(findSample(t, samples, "sample-fact-001"))
	if noCitation.Verdict != domain.VerdictPass || noCitation.Evidence != nil {
		t.Fatalf("无引用样本应为空证据通过: %+v", noCitation)
	}
}

func TestCalculationJudge(t *testing.T) {
	samples := mock.Samples()

	wrong := JudgeCalculationError(findSample(t, samples, "sample-calc-001"))
	if wrong.Verdict != domain.VerdictError {
		t.Fatalf("180 vs 216 应判定计算错误: %+v", wrong)
	}
	if len(wrong.Evidence) != 2 {
		t.Fatalf("计算错误应包含答案与参考两条证据: %+v", wrong.Evidence)
	}

	right := JudgeCalculationError(findSample(t, samples, "sample-calc-002"))
	if right.Verdict != domain.VerdictPass {
		t.Fatalf("108 元样本应通过: %+v", right)
	}

	vacuous := JudgeCalculationError(findSample(t, samples, "sample-fact-001"))
	if vacuous.Verdict != domain.VerdictPass || vacuous.Evidence != nil {
		t.Fatalf("无计算样本应空证据通过: %+v", vacuous)
	}
}

func TestCoverageJudge(t *testing.T) {
	samples := mock.Samples()

	covered := JudgeUncoveredIssue(findSample(t, samples, "sample-fact-001"))
	if covered.Verdict != domain.VerdictPass {
		t.Fatalf("关键项已覆盖应通过: %+v", covered)
	}

	missingEnv := JudgeUncoveredIssue(findSample(t, samples, "sample-coverage-001"))
	if missingEnv.Verdict != domain.VerdictError ||
		missingEnv.Reason != "答案未覆盖问题要求：环境影响" {
		t.Fatalf("缺少环境影响应判定未覆盖: %+v", missingEnv)
	}

	missingRuntime := JudgeUncoveredIssue(findSample(t, samples, "sample-coverage-002"))
	if missingRuntime.Verdict != domain.VerdictError ||
		missingRuntime.Reason != "答案未覆盖问题要求：运行时指标" {
		t.Fatalf("缺少运行时指标应判定未覆盖: %+v", missingRuntime)
	}

	noIssues := domain.Sample{ID: "x", Answer: domain.MockAnswer{Text: "内容"}}
	low := JudgeUncoveredIssue(noIssues)
	if !low.LowConfidence || low.Confidence != domain.ConfidenceLow {
		t.Fatalf("缺少关键项定义应为低置信: %+v", low)
	}
}
