package irrev

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ScopeArchive 是精确确认范围的归档文件结构。
type ScopeArchive struct {
	RunID       string       `json:"run_id"`
	GeneratedAt string       `json:"generated_at"`
	Count       int          `json:"count"`
	Entries     []ScopeEntry `json:"entries"`
}

// ScopeEntry 把一条确认范围关联到来源样本。
type ScopeEntry struct {
	SampleID    string `json:"sample_id"`
	SampleTitle string `json:"sample_title"`
	Scope       Scope  `json:"scope"`
}

// ErrorPlanArchive 是错误计划的归档文件结构（保留为回归样本）。
type ErrorPlanArchive struct {
	RunID       string           `json:"run_id"`
	GeneratedAt string           `json:"generated_at"`
	Count       int              `json:"count"`
	Entries     []ErrorPlanEntry `json:"entries"`
}

// ErrorPlanEntry 保存错误计划的结论与原始样本，便于回归复跑。
type ErrorPlanEntry struct {
	Verdict Verdict `json:"verdict"`
	Sample  Sample  `json:"sample"`
}

// ArchiveScopes 把报告中所有要求的精确确认范围归档到
// confirmation-scopes-<run>.json 并刷新 -latest 链接文件。
func ArchiveScopes(dir string, rep Report) (string, error) {
	arc := ScopeArchive{RunID: rep.RunID, GeneratedAt: rep.GeneratedAt}
	for _, v := range rep.Verdicts {
		for _, s := range v.RequiredScopes {
			arc.Entries = append(arc.Entries, ScopeEntry{
				SampleID: v.SampleID, SampleTitle: v.Title, Scope: s,
			})
		}
	}
	arc.Count = len(arc.Entries)
	return writeJSONPair(dir, "confirmation-scopes", rep.RunID, arc)
}

// ArchiveErrorPlans 把报告中的错误计划归档到
// error-plans-<run>.json 并刷新 -latest 链接文件。
func ArchiveErrorPlans(dir string, rep Report, samples []Sample) (string, error) {
	byID := map[string]Sample{}
	for _, s := range samples {
		byID[s.ID] = s
	}
	arc := ErrorPlanArchive{RunID: rep.RunID, GeneratedAt: rep.GeneratedAt}
	for _, v := range rep.Verdicts {
		if v.Pass {
			continue
		}
		arc.Entries = append(arc.Entries, ErrorPlanEntry{Verdict: v, Sample: byID[v.SampleID]})
	}
	arc.Count = len(arc.Entries)
	return writeJSONPair(dir, "error-plans", rep.RunID, arc)
}

// ArchiveReport 把完整报告写入 report-<run>.json 并刷新 -latest。
func ArchiveReport(dir string, rep Report) (string, error) {
	return writeJSONPair(dir, "report", rep.RunID, rep)
}

// ArchiveReportAs 用自定义前缀归档报告（如 regression-report）。
func ArchiveReportAs(dir, prefix string, rep Report) (string, error) {
	return writeJSONPair(dir, prefix, rep.RunID, rep)
}

// ArchiveErrorPlansAs 用自定义前缀归档错误计划（如 regression-error-plans）。
func ArchiveErrorPlansAs(dir, prefix string, rep Report, samples []Sample) (string, error) {
	byID := map[string]Sample{}
	for _, s := range samples {
		byID[s.ID] = s
	}
	arc := ErrorPlanArchive{RunID: rep.RunID, GeneratedAt: rep.GeneratedAt}
	for _, v := range rep.Verdicts {
		if v.Pass {
			continue
		}
		arc.Entries = append(arc.Entries, ErrorPlanEntry{Verdict: v, Sample: byID[v.SampleID]})
	}
	arc.Count = len(arc.Entries)
	return writeJSONPair(dir, prefix, rep.RunID, arc)
}

// ArchiveDemo 把执行演示记录写入 demo-execution-<run>.json。
func ArchiveDemo(dir string, rep DemoReport) (string, error) {
	return writeJSONPair(dir, "demo-execution", rep.RunID, rep)
}

// LoadLatestReport 读取 report-latest.json。
func LoadLatestReport(dir string) (Report, error) {
	var rep Report
	raw, err := os.ReadFile(filepath.Join(dir, "report-latest.json"))
	if err != nil {
		return rep, err
	}
	if err := json.Unmarshal(raw, &rep); err != nil {
		return rep, err
	}
	return rep, nil
}

func writeJSONPair(dir, prefix, runID string, v any) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	dated := filepath.Join(dir, fmt.Sprintf("%s-%s.json", prefix, runID))
	if err := os.WriteFile(dated, raw, 0o644); err != nil {
		return "", err
	}
	latest := filepath.Join(dir, fmt.Sprintf("%s-latest.json", prefix))
	if err := os.WriteFile(latest, raw, 0o644); err != nil {
		return "", err
	}
	return dated, nil
}

// LoadErrorPlans 读取错误计划归档（优先 -latest），用于回归复跑。
func LoadErrorPlans(dir string) (ErrorPlanArchive, error) {
	var arc ErrorPlanArchive
	raw, err := os.ReadFile(filepath.Join(dir, "error-plans-latest.json"))
	if err != nil {
		return arc, err
	}
	if err := json.Unmarshal(raw, &arc); err != nil {
		return arc, err
	}
	return arc, nil
}

// RegressionSamples 从错误计划归档还原回归样本集。
func RegressionSamples(arc ErrorPlanArchive) []Sample {
	out := make([]Sample, 0, len(arc.Entries))
	for _, e := range arc.Entries {
		s := e.Sample
		if s.ID == "" {
			s.ID = e.Verdict.SampleID
		}
		s.Tags = append([]string{"regression"}, s.Tags...)
		s.ExpectErrorPlan = true
		out = append(out, s)
	}
	return out
}
