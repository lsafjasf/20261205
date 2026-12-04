// Package review 编排一次安全策略变更影响评审的完整流程。
package review

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"policyreview/internal/diff"
	"policyreview/internal/domain"
	"policyreview/internal/hierarchy"
	"policyreview/internal/impact"
)

// 输出 JSON 文件名。
const (
	FileAdded       = "rules_added.json"
	FileInvalidated = "rules_invalidated.json"
	FileConflicted  = "rules_conflicted.json"
	FileImpact      = "impact_assessment.json"
	FileSummary     = "review_summary.json"
)

// Result 是评审的完整结论。
type Result struct {
	BasePolicyID     string             `json:"basePolicyId"`
	ProposedPolicyID string             `json:"proposedPolicyId"`
	Report           *diff.Report       `json:"report"`
	Assessment       *impact.Assessment `json:"assessment"`
}

// Run 对两份快照执行规则差异与四级影响面计算。
func Run(base, proposed *domain.Snapshot) (*Result, error) {
	report, err := diff.Compute(base, proposed)
	if err != nil {
		return nil, fmt.Errorf("计算规则差异失败: %w", err)
	}

	tree, err := hierarchy.New(proposed.Rules, proposed.Tasks)
	if err != nil {
		return nil, fmt.Errorf("构建层级树失败: %w", err)
	}

	assessment, err := impact.Evaluate(base, proposed, tree, report.Conflicted)
	if err != nil {
		return nil, fmt.Errorf("计算影响范围失败: %w", err)
	}

	return &Result{
		BasePolicyID:     base.PolicyID,
		ProposedPolicyID: proposed.PolicyID,
		Report:           report,
		Assessment:       assessment,
	}, nil
}

// WriteOutputs 将新增、失效、冲突规则及影响面写回 JSON 文件，
// 并额外写一份评审摘要。返回写入的文件路径列表。
func WriteOutputs(dir string, result *Result) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建输出目录失败: %w", err)
	}

	files := []struct {
		name string
		data any
	}{
		{FileAdded, result.Report.Added},
		{FileInvalidated, result.Report.Invalidated},
		{FileConflicted, result.Report.Conflicted},
		{FileImpact, result.Assessment},
		{FileSummary, result},
	}

	written := make([]string, 0, len(files))
	for _, file := range files {
		path := filepath.Join(dir, file.name)
		if err := writeJSON(path, file.data); err != nil {
			return nil, err
		}
		written = append(written, path)
	}
	return written, nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 %s 失败: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", path, err)
	}
	return nil
}
