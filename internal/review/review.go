package review

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"review-sampler/internal/model"
)

const (
	DecisionApproved = "approved"
	DecisionRejected = "rejected"
)

// Result 汇总一次复核回写的处理结果。
type Result struct {
	Applied         []string
	Skipped         []string
	RejectedWritten int
	EvalTotal       int
}

// Apply 把本地 mock 的复核决定应用到样本库：
//   - approved/rejected 结论回写样本状态与 Review；
//   - rejected 样本幂等回写到评测集（按指纹合并 MergedIDs）；
//   - 非本次抽样样本或未知决定跳过并记录。
func Apply(
	library []model.Sample,
	evalSet []model.EvalCase,
	decisions []model.Decision,
	sampledIDs []string,
	now time.Time,
) ([]model.Sample, []model.EvalCase, Result, error) {
	eligible := make(map[string]bool, len(sampledIDs))
	for _, id := range sampledIDs {
		eligible[id] = true
	}

	byID := make(map[string]int, len(library))
	for i := range library {
		byID[library[i].ID] = i
	}
	evalByFP := make(map[string]int, len(evalSet))
	for i := range evalSet {
		evalByFP[evalSet[i].Fingerprint] = i
	}

	result := Result{Applied: []string{}, Skipped: []string{}}
	for _, d := range decisions {
		if d.Decision != DecisionApproved && d.Decision != DecisionRejected {
			return nil, nil, result, fmt.Errorf(
				"样本 %s 的决定无效: %q", d.SampleID, d.Decision)
		}
		pos, ok := byID[d.SampleID]
		if !ok || !eligible[d.SampleID] {
			result.Skipped = append(result.Skipped, d.SampleID)
			continue
		}

		s := &library[pos]
		reviewer := d.Reviewer
		if reviewer == "" {
			reviewer = "mock-reviewer"
		}
		s.Review = &model.Review{
			Reviewer:   reviewer,
			Decision:   d.Decision,
			Reason:     d.Reason,
			ReviewedAt: now,
		}
		s.UpdatedAt = now
		if d.Decision == DecisionApproved {
			s.Status = model.StatusApproved
		} else {
			s.Status = model.StatusRejected
			evalSet = writeback(evalSet, evalByFP, *s, d, now)
			result.RejectedWritten++
		}
		result.Applied = append(result.Applied, d.SampleID)
	}

	sort.Strings(result.Applied)
	sort.Strings(result.Skipped)
	result.EvalTotal = len(evalSet)
	return library, evalSet, result, nil
}

// writeback 幂等回写：指纹已存在则合并来源 ID，否则新增评测条目。
func writeback(
	evalSet []model.EvalCase,
	index map[string]int,
	s model.Sample,
	d model.Decision,
	now time.Time,
) []model.EvalCase {
	reviewer := d.Reviewer
	if reviewer == "" {
		reviewer = "mock-reviewer"
	}
	if pos, ok := index[s.Fingerprint]; ok {
		existing := &evalSet[pos]
		existing.MergedIDs = mergeIDs(existing.MergedIDs, existing.SourceID,
			s.ID, s.MergedIDs)
		existing.Reason = d.Reason
		existing.Reviewer = reviewer
		existing.ReviewedAt = now
		return evalSet
	}

	entry := model.EvalCase{
		Fingerprint: s.Fingerprint,
		SourceID:    s.ID,
		Prompt:      s.Prompt,
		Output:      s.Output,
		Model:       s.Model,
		FailureType: s.FailureType,
		RiskLevel:   s.RiskLevel,
		Reason:      d.Reason,
		Reviewer:    reviewer,
		ReviewedAt:  now,
		MergedIDs:   append([]string(nil), s.MergedIDs...),
	}
	index[s.Fingerprint] = len(evalSet)
	return append(evalSet, entry)
}

func mergeIDs(existing []string, sourceID string, newID string, extra []string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range existing {
		add(id)
	}
	add(sourceID)
	add(newID)
	for _, id := range extra {
		add(id)
	}
	sort.Strings(out)
	return out
}

// ErrNoSampled 在没有任何抽样结论可应用时返回。
var ErrNoSampled = errors.New("没有待复核的抽样样本")
