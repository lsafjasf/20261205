package model

import "time"

// SampleStatus 记录样本在样本库中的复核状态。
type SampleStatus string

const (
	StatusPending   SampleStatus = "pending_review"
	StatusApproved  SampleStatus = "approved"
	StatusRejected  SampleStatus = "rejected"
	StatusUnsampled SampleStatus = "unsampled"
)

// Sample 是样本库中的候选评测样本。
type Sample struct {
	ID          string       `json:"id"`
	Prompt      string       `json:"prompt"`
	Output      string       `json:"output"`
	Model       string       `json:"model"`
	FailureType string       `json:"failure_type"`
	RiskLevel   string       `json:"risk_level"`
	Success     bool         `json:"success"`
	Fingerprint string       `json:"fingerprint"`
	Status      SampleStatus `json:"status"`
	Review      *Review      `json:"review,omitempty"`
	FirstSeen   time.Time    `json:"first_seen"`
	UpdatedAt   time.Time    `json:"updated_at"`
	MergedIDs   []string     `json:"merged_ids,omitempty"`
}

// Review 保存人工复核结论。
type Review struct {
	Reviewer   string    `json:"reviewer"`
	Decision   string    `json:"decision"`
	Reason     string    `json:"reason"`
	ReviewedAt time.Time `json:"reviewed_at"`
}

// EvalCase 是评测集中的条目，被否决的样本回写到这里。
type EvalCase struct {
	Fingerprint string    `json:"fingerprint"`
	SourceID    string    `json:"source_id"`
	Prompt      string    `json:"prompt"`
	Output      string    `json:"output"`
	Model       string    `json:"model"`
	FailureType string    `json:"failure_type"`
	RiskLevel   string    `json:"risk_level"`
	Reason      string    `json:"reason"`
	Reviewer    string    `json:"reviewer"`
	ReviewedAt  time.Time `json:"reviewed_at"`
	MergedIDs   []string  `json:"merged_ids,omitempty"`
}

// Decision 是本地 mock 的人工复核决定输入。
type Decision struct {
	SampleID string `json:"sample_id"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	Reviewer string `json:"reviewer"`
}

// MergeInfo 记录一次重复样本合并的结果。
type MergeInfo struct {
	KeptID      string   `json:"kept_id"`
	Fingerprint string   `json:"fingerprint"`
	DroppedIDs  []string `json:"dropped_ids"`
	Count       int      `json:"count"`
}

// Gap 描述一个分层的覆盖缺口。
type Gap struct {
	FailureType string  `json:"failure_type"`
	Model       string  `json:"model"`
	RiskLevel   string  `json:"risk_level"`
	Total       int     `json:"total"`
	Sampled     int     `json:"sampled"`
	Coverage    float64 `json:"coverage"`
	Kind        string  `json:"kind"`
	Detail      string  `json:"detail"`
}

// StratumStat 是单个分层的采样统计。
type StratumStat struct {
	FailureType string  `json:"failure_type"`
	Model       string  `json:"model"`
	RiskLevel   string  `json:"risk_level"`
	Total       int     `json:"total"`
	Sampled     int     `json:"sampled"`
	Ratio       float64 `json:"ratio"`
}

// Report 保存一次分层采样的采样比例与覆盖缺口，由 JSON 文件持久化。
type Report struct {
	GeneratedAt        time.Time     `json:"generated_at"`
	Seed               int64         `json:"seed"`
	TargetRatio        float64       `json:"target_ratio"`
	OverallRatio       float64       `json:"overall_ratio"`
	FailureRatio       float64       `json:"failure_ratio"`
	SuccessRatio       float64       `json:"success_ratio"`
	CandidateCount     int           `json:"candidate_count"`
	AfterMergeCount    int           `json:"after_merge_count"`
	SampledCount       int           `json:"sampled_count"`
	FailureTotal       int           `json:"failure_total"`
	FailureSampled     int           `json:"failure_sampled"`
	SuccessTotal       int           `json:"success_total"`
	SuccessSampled     int           `json:"success_sampled"`
	SampledIDs         []string      `json:"sampled_ids"`
	Merges             []MergeInfo   `json:"merges"`
	Strata             []StratumStat `json:"strata"`
	Gaps               []Gap         `json:"gaps"`
	ExpectedStrata     []string      `json:"expected_strata"`
	MissingStrata      []string      `json:"missing_strata"`
	PartialStrata      []string      `json:"partial_strata"`
	WritebackRejected  int           `json:"writeback_rejected,omitempty"`
	WritebackEvalTotal int           `json:"writeback_eval_total,omitempty"`
}
