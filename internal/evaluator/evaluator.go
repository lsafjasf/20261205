// Package evaluator runs the four independent, evidence-based hallucination
// judges over mock-model answers and produces the persisted JSON report.
package evaluator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hallucination-eval/internal/domain"
	"hallucination-eval/internal/mock"
)

// EngineVersion is the Go standard-library level the implementation targets.
const EngineVersion = "1.24"

// Config controls evaluation thresholds and the output location.
type Config struct {
	MinPerCategory int
	MinTotal       int
	OutputPath     string
}

// DefaultConfig returns the thresholds matching the persisted report schema.
func DefaultConfig() Config {
	return Config{
		MinPerCategory: 2,
		MinTotal:       7,
		OutputPath:     filepath.Join("artifacts", "hallucination-evaluation.json"),
	}
}

type judgeFunc func(domain.Sample) domain.Judgment

var judges = map[domain.Category]judgeFunc{
	domain.CategoryFactualError:     JudgeFactualError,
	domain.CategoryCitationMismatch: JudgeCitationMismatch,
	domain.CategoryCalculationError: JudgeCalculationError,
	domain.CategoryUncoveredIssue:   JudgeUncoveredIssue,
}

// Run evaluates the provided samples with a local mock model and returns the
// full report. The report is also written to cfg.OutputPath.
func Run(samples []domain.Sample, cfg Config) (*domain.Report, error) {
	model := mock.New()
	answered := make([]domain.Sample, 0, len(samples))
	for _, sample := range samples {
		answer, err := model.Generate(sample)
		if err != nil {
			return nil, fmt.Errorf("样本 %s 生成失败: %w", sample.ID, err)
		}
		sample.Answer = answer
		answered = append(answered, sample)
	}

	judgments := collectJudgments(answered)
	summaries := summarize(judgments, cfg)

	report := &domain.Report{
		SchemaVersion: 1,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Engine: domain.EngineInfo{
			Language:   "go",
			Version:    EngineVersion,
			StdlibOnly: true,
		},
		Model: domain.ModelInfo{
			Mode:     "local_mock",
			Provider: "fixture",
			Calls:    model.Calls(),
		},
		SampleCount: len(answered),
		MinimumSamples: domain.MinimumSamples{
			PerCategory: cfg.MinPerCategory,
			Total:       cfg.MinTotal,
		},
		Categories: summaries,
		Judgments:  judgments,
	}

	applyConfidence(report, cfg)
	if err := SaveReport(report, cfg.OutputPath); err != nil {
		return nil, err
	}
	return report, nil
}

func collectJudgments(samples []domain.Sample) []domain.Judgment {
	var judgments []domain.Judgment
	for _, sample := range samples {
		for _, category := range domain.AllCategories() {
			if !categoryApplies(sample, category) {
				continue
			}
			judgment := judges[category](sample)
			judgment.ID = fmt.Sprintf("%s:%s", sample.ID, category)
			judgments = append(judgments, judgment)
		}
	}
	return judgments
}

// categoryApplies reports whether a category has judgeable evidence in the
// sample. Inapplicable samples are excluded from the category's sample count
// so insufficient evidence surfaces as low confidence instead of fake passes.
func categoryApplies(sample domain.Sample, category domain.Category) bool {
	switch category {
	case domain.CategoryFactualError:
		return len(sample.ReferenceFacts) > 0
	case domain.CategoryCitationMismatch:
		return len(sample.Answer.Citations) > 0
	case domain.CategoryCalculationError:
		return sample.Answer.Calculation != nil && len(sample.ReferenceCalcs) > 0
	case domain.CategoryUncoveredIssue:
		return true
	default:
		return false
	}
}

func summarize(judgments []domain.Judgment, cfg Config) []domain.CategorySummary {
	summaries := make([]domain.CategorySummary, 0, len(domain.AllCategories()))
	for _, category := range domain.AllCategories() {
		summary := domain.CategorySummary{
			Category: category,
			Label:    category.Label(),
		}
		for _, judgment := range judgments {
			if judgment.Category != category {
				continue
			}
			summary.Samples++
			if judgment.Verdict == domain.VerdictError {
				summary.Errors++
			} else {
				summary.Passes++
			}
			if judgment.LowConfidence {
				summary.LowConfidence = true
			}
		}
		if summary.Samples > 0 {
			summary.ErrorRate = float64(summary.Errors) / float64(summary.Samples)
		}
		if summary.Samples < cfg.MinPerCategory || summary.LowConfidence {
			summary.Confidence = domain.ConfidenceLow
			summary.LowConfidence = true
		} else {
			summary.Confidence = domain.ConfidenceHigh
		}
		summaries = append(summaries, summary)
	}
	return summaries
}

func applyConfidence(report *domain.Report, cfg Config) {
	var reasons []string
	totalScored := 0
	for _, summary := range report.Categories {
		totalScored += summary.Samples
		if summary.Samples < cfg.MinPerCategory {
			reasons = append(reasons, fmt.Sprintf(
				"类别 %s 仅 %d 个样本，低于每类最低 %d 个的要求",
				summary.Label, summary.Samples, cfg.MinPerCategory))
		} else if summary.LowConfidence {
			reasons = append(reasons, fmt.Sprintf(
				"类别 %s 存在证据不足的判定，需人工复核", summary.Label))
		}
	}
	if totalScored < cfg.MinTotal {
		reasons = append(reasons, fmt.Sprintf(
			"总判定样本量 %d 低于最低 %d 的要求", totalScored, cfg.MinTotal))
	}

	report.LowConfidence = len(reasons) > 0
	if report.LowConfidence {
		report.Confidence = domain.ConfidenceLow
		report.LowConfidenceReasons = reasons
	} else {
		report.Confidence = domain.ConfidenceHigh
		report.LowConfidenceReasons = []string{}
	}
}

// SaveReport writes the report as indented JSON, creating parent directories.
func SaveReport(report *domain.Report, outputPath string) error {
	if outputPath == "" {
		return fmt.Errorf("输出路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化评测报告失败: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return fmt.Errorf("写入评测报告失败: %w", err)
	}
	return nil
}

// LoadReport reads a previously persisted report.
func LoadReport(path string) (*domain.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取评测报告失败: %w", err)
	}
	var report domain.Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("解析评测报告失败: %w", err)
	}
	return &report, nil
}
