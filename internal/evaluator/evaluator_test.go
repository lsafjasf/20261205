package evaluator

import (
	"path/filepath"
	"testing"

	"hallucination-eval/internal/domain"
	"hallucination-eval/internal/mock"
)

func TestRunFullReport(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OutputPath = filepath.Join(t.TempDir(), "report.json")

	report, err := Run(mock.Samples(), cfg)
	if err != nil {
		t.Fatalf("Run 返回错误: %v", err)
	}
	if report.SampleCount != 8 || report.Model.Calls != 8 {
		t.Fatalf("应评测 8 个样本并调用 8 次 mock，得到 %d/%d",
			report.SampleCount, report.Model.Calls)
	}
	if report.LowConfidence || report.Confidence != domain.ConfidenceHigh {
		t.Fatalf("完整样本集应为高置信: %+v", report.LowConfidenceReasons)
	}
	// 8 个样本：事实 7、引用 2、计算 2、覆盖 8，共 19 条适用判定。
	if len(report.Judgments) != 19 {
		t.Fatalf("应产生 19 条适用判定，得到 %d", len(report.Judgments))
	}

	expectedErrors := map[domain.Category]int{
		domain.CategoryFactualError:     2,
		domain.CategoryCitationMismatch: 2,
		domain.CategoryCalculationError: 1,
		domain.CategoryUncoveredIssue:   2,
	}
	for _, summary := range report.Categories {
		if summary.Errors != expectedErrors[summary.Category] {
			t.Fatalf("类别 %s 错误数 = %d，期望 %d",
				summary.Category, summary.Errors, expectedErrors[summary.Category])
		}
	}

	loaded, err := LoadReport(cfg.OutputPath)
	if err != nil {
		t.Fatalf("报告应能从 JSON 重新加载: %v", err)
	}
	if len(loaded.Judgments) != len(report.Judgments) {
		t.Fatalf("持久化判定数量不一致: %d vs %d",
			len(loaded.Judgments), len(report.Judgments))
	}
}

func TestRunLowConfidenceOnInsufficientSamples(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OutputPath = filepath.Join(t.TempDir(), "report-low.json")

	// 仅取前两个样本：引用、计算类别没有适用样本，必须报告低置信。
	report, err := Run(mock.Samples()[:2], cfg)
	if err != nil {
		t.Fatalf("Run 返回错误: %v", err)
	}
	if !report.LowConfidence || report.Confidence != domain.ConfidenceLow {
		t.Fatal("样本不足时必须标记低置信")
	}
	if len(report.LowConfidenceReasons) == 0 {
		t.Fatal("低置信必须给出具体原因")
	}

	for _, summary := range report.Categories {
		switch summary.Category {
		case domain.CategoryCitationMismatch, domain.CategoryCalculationError:
			if !summary.LowConfidence || summary.Confidence != domain.ConfidenceLow {
				t.Fatalf("类别 %s 样本为 0 时应为低置信", summary.Category)
			}
		}
	}
	if len(report.Judgments) != 4 {
		t.Fatalf("两个样本应产生 2 条事实 + 2 条覆盖 = 4 条判定，得到 %d",
			len(report.Judgments))
	}
}
