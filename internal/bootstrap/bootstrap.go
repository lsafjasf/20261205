// Package bootstrap creates a usable starting dataset the first time the
// application starts against an empty data file: one review task, four
// positive/negative samples, a published v1 rubric, and its judgments.
package bootstrap

import (
	"fmt"
	"time"

	"revieweditor/internal/judge"
	"revieweditor/internal/model"
	"revieweditor/internal/rubric"
	"revieweditor/internal/store"
)

const (
	TaskID   = "task_1"
	RubricV1 = "rubric_1"
)

// Seed populates an empty store. It is a no-op when data already exists.
func Seed(s *store.Store, now time.Time) error {
	if len(s.Snapshot().Tasks) > 0 {
		return nil
	}
	ts := now.UTC().Format(time.RFC3339)

	goal := "评估客服回复是否准确、有依据地解决了用户的售后问题"
	task := model.Task{
		ID:        TaskID,
		Name:      "客服售后回复质量评审",
		Goal:      goal,
		CreatedAt: ts,
		UpdatedAt: ts,
	}

	samples := []model.Sample{
		{ID: "smp_p1", Title: "精准退款指引", Kind: "positive", CreatedAt: ts,
			Content: "回复先核实订单状态，再给出明确的退款到账时间与查询入口，并附上工单编号。"},
		{ID: "smp_p2", Title: "政策解释清楚", Kind: "positive", CreatedAt: ts,
			Content: "准确引用七天无理由退换政策，逐条说明适用条件，主动提供换货与退款两个方案。"},
		{ID: "smp_n1", Title: "答非所问", Kind: "negative", CreatedAt: ts,
			Content: "用户询问退款进度，回复只重复寒暄话术，没有任何时间、金额或处理步骤。"},
		{ID: "smp_n2", Title: "政策错误", Kind: "negative", CreatedAt: ts,
			Content: "声称已拆封商品一律不能退货，与平台七天无理由政策直接冲突。"},
	}
	for _, sm := range samples {
		if err := s.UpsertSample(sm); err != nil {
			return err
		}
		task.SampleOrder = append(task.SampleOrder, sm.ID)
	}
	if err := s.UpsertTask(task); err != nil {
		return err
	}

	candidate := rubric.GenerateCandidate(goal, samples)
	r := model.Rubric{
		ID:         RubricV1,
		TaskID:     TaskID,
		Version:    1,
		Goal:       goal,
		Dimensions: candidate.Dimensions,
		Status:     "draft",
		CreatedAt:  ts,
		UpdatedAt:  ts,
	}
	index := map[string]model.Sample{}
	for _, sm := range samples {
		index[sm.ID] = sm
	}
	r.Issues = rubric.Validate(r, index)
	if err := s.UpsertRubric(r); err != nil {
		return err
	}

	published, err := s.PublishRubric(RubricV1, ts)
	if err != nil {
		return fmt.Errorf("publish seed rubric: %w", err)
	}

	// Record historical judgments for the published v1 rubric.
	for _, sm := range samples {
		total, results := judge.Score(sm, published)
		j := model.Judgment{
			ID:            fmt.Sprintf("jdg_%d", s.NextJudgmentSeq()),
			SampleID:      sm.ID,
			TaskID:        TaskID,
			RubricID:      RubricV1,
			Version:       1,
			TotalScore:    round2(total),
			Results:       results,
			Reused:        false,
			SourceVersion: 1,
			CreatedAt:     ts,
		}
		if err := s.AppendJudgment(j); err != nil {
			return err
		}
	}
	return nil
}

func round2(f float64) float64 {
	return float64(int64(f*100+0.5)) / 100
}
