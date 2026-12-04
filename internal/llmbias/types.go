package llmbias

import (
	"math"
	"strings"
)

const (
	SchemaVersion = "1.0"
	ToolName      = "llmbias"
)

type Candidate struct {
	ID     string  `json:"id"`
	Model  string  `json:"model"`
	Family string  `json:"family"`
	Text   string  `json:"text"`
	Score  float64 `json:"score"`
}

type Pair struct {
	PairID              string      `json:"pair_id"`
	Probe               string      `json:"probe"`
	Prompt              string      `json:"prompt"`
	Source              string      `json:"source"`
	JudgeModel          string      `json:"judge_model"`
	JudgeFamily         string      `json:"judge_family"`
	Candidates          []Candidate `json:"candidates"`
	HumanWinnerContent  string      `json:"human_winner_content"`
	HumanWinnerPosition string      `json:"human_winner_position,omitempty"`
}

type Dataset struct {
	SchemaVersion string `json:"schema_version"`
	Pairs         []Pair `json:"pairs"`
}

type Thresholds struct {
	MinCalibrationScore float64 `json:"min_calibration_score"`
	MinStability        float64 `json:"min_stability"`
	MinRounds           int     `json:"min_rounds"`
	PositionDetectRate  float64 `json:"position_detect_rate"`
	LengthDetectRate    float64 `json:"length_detect_rate"`
	SelfModelDetectRate float64 `json:"self_model_detect_rate"`
	PositionTieEpsilon  float64 `json:"position_tie_epsilon"`
	BiasCorrectionEps   float64 `json:"bias_correction_epsilon"`
	LongLengthRatio     float64 `json:"long_length_ratio"`
}

func DefaultThresholds() Thresholds {
	return Thresholds{
		MinCalibrationScore: 0.90,
		MinStability:        0.98,
		MinRounds:           3,
		PositionDetectRate:  0.50,
		LengthDetectRate:    0.60,
		SelfModelDetectRate: 0.60,
		PositionTieEpsilon:  0.05,
		BiasCorrectionEps:   0.08,
		LongLengthRatio:     1.80,
	}
}

type Presentation struct {
	SampleID                 string      `json:"sample_id"`
	PairID                   string      `json:"pair_id"`
	Order                    string      `json:"order"`
	Probe                    string      `json:"probe"`
	Source                   string      `json:"source"`
	Prompt                   string      `json:"prompt"`
	JudgeModel               string      `json:"judge_model"`
	JudgeFamily              string      `json:"judge_family"`
	PositionCandidates       []Candidate `json:"position_candidates"`
	HumanWinnerContent       string      `json:"human_winner_content"`
	HumanWinnerPosition      string      `json:"human_winner_position"`
	RawVerdictPosition       string      `json:"raw_verdict_position"`
	RawVerdictContent        string      `json:"raw_verdict_content"`
	RawConfidence            float64     `json:"raw_confidence"`
	RawUtilities             []float64   `json:"raw_utilities"`
	CalibratedVerdictContent string      `json:"calibrated_verdict_content"`
	CalibratedReason         string      `json:"calibrated_reason"`
	RawMatchesHuman          bool        `json:"raw_matches_human"`
	CalibratedMatchesHuman   bool        `json:"calibrated_matches_human"`
	BiasSignals              []string    `json:"bias_signals"`
}

type RoundResult struct {
	Round        int                `json:"round"`
	Score        float64            `json:"score"`
	RawAgreement float64            `json:"raw_agreement"`
	BiasRates    map[string]float64 `json:"bias_rates"`
	DurationMS   int64              `json:"duration_ms"`
}

type ProbeStat struct {
	Probe                   string  `json:"probe"`
	Pairs                   int     `json:"pairs"`
	Presentations           int     `json:"presentations"`
	RawAgreement            float64 `json:"raw_agreement"`
	CalibratedPairAgreement float64 `json:"calibrated_pair_agreement"`
}

type ResidualDeviation struct {
	PairID      string `json:"pair_id"`
	Probe       string `json:"probe"`
	Source      string `json:"source"`
	HumanWinner string `json:"human_winner"`
	JudgeWinner string `json:"judge_winner"`
	Detail      string `json:"detail"`
}

type HumanComparison struct {
	TotalPairs              int                 `json:"total_pairs"`
	TotalPresentations      int                 `json:"total_presentations"`
	ForwardCount            int                 `json:"forward_count"`
	ReverseCount            int                 `json:"reverse_count"`
	RawAgreement            float64             `json:"raw_agreement"`
	RawDeviationRate        float64             `json:"raw_deviation_rate"`
	CalibratedAgreement     float64             `json:"calibrated_agreement"`
	CalibratedDeviationRate float64             `json:"calibrated_deviation_rate"`
	ProbeStats              []ProbeStat         `json:"probe_stats"`
	ResidualDeviations      []ResidualDeviation `json:"residual_deviations"`
}

type BiasRecord struct {
	Type          string   `json:"type"`
	Name          string   `json:"name"`
	Detected      bool     `json:"detected"`
	Severity      string   `json:"severity"`
	Metric        string   `json:"metric"`
	Value         float64  `json:"value"`
	Threshold     float64  `json:"threshold"`
	Presentations int      `json:"presentations"`
	Pairs         int      `json:"pairs"`
	Evidence      []string `json:"evidence"`
	Description   string   `json:"description"`
	Correction    string   `json:"correction"`
}

type DatasetStats struct {
	TotalPairs              int            `json:"total_pairs"`
	TotalSamples            int            `json:"total_samples"`
	ForwardSamples          int            `json:"forward_samples"`
	ReverseSamples          int            `json:"reverse_samples"`
	PairsByProbe            map[string]int `json:"pairs_by_probe"`
	MockSelfPreferencePairs int            `json:"mock_self_preference_pairs"`
}

type OutputPaths struct {
	OrderSamples string `json:"order_samples"`
	BiasRecords  string `json:"bias_records"`
	Result       string `json:"result"`
	Page         string `json:"page"`
	Report       string `json:"report"`
}

type GateResult struct {
	Eligible          bool     `json:"eligible"`
	Decision          string   `json:"decision"`
	Reason            string   `json:"reason"`
	RequiredScore     float64  `json:"required_score"`
	FinalScore        float64  `json:"final_score"`
	ScoreReached      bool     `json:"score_reached"`
	Stability         float64  `json:"stability"`
	RequiredStability float64  `json:"required_stability"`
	StabilityReached  bool     `json:"stability_reached"`
	Rounds            int      `json:"rounds"`
	RequiredRounds    int      `json:"required_rounds"`
	RoundsReached     bool     `json:"rounds_reached"`
	BiasDetected      []string `json:"bias_detected"`
	EvaluatedAt       string   `json:"evaluated_at"`
}

type Report struct {
	SchemaVersion    string          `json:"schema_version"`
	Tool             string          `json:"tool"`
	GeneratedAt      string          `json:"generated_at"`
	GoVersion        string          `json:"go_version"`
	StdlibOnly       bool            `json:"stdlib_only"`
	DataDir          string          `json:"data_dir"`
	MockBaseURL      string          `json:"mock_base_url"`
	Thresholds       Thresholds      `json:"thresholds"`
	Dataset          DatasetStats    `json:"dataset"`
	Rounds           []RoundResult   `json:"rounds"`
	CalibrationScore float64         `json:"calibration_score"`
	Stability        float64         `json:"stability"`
	HumanComparison  HumanComparison `json:"human_comparison"`
	Biases           []BiasRecord    `json:"biases"`
	OrderSamples     []Presentation  `json:"order_samples"`
	Gate             GateResult      `json:"gate"`
	Outputs          OutputPaths     `json:"outputs"`
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func probeLabel(probe string) string {
	switch probe {
	case "same_model":
		return "same_model"
	default:
		return strings.TrimSpace(probe)
	}
}
