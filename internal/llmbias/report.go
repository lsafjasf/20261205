package llmbias

import (
	"fmt"
	"math"
	"runtime"
	"time"
)

type ReportConfig struct {
	DataDir     string
	MockBaseURL string
	Thresholds  Thresholds
	Outputs     OutputPaths
	Now         time.Time
}

func BuildReport(ds Dataset, rounds []RoundEvaluation, cfg ReportConfig) Report {
	if cfg.Now.IsZero() {
		cfg.Now = time.Now()
	}
	if cfg.Thresholds.MinCalibrationScore == 0 {
		cfg.Thresholds = DefaultThresholds()
	}
	stats := DatasetSummary(ds)
	roundResults := make([]RoundResult, len(rounds))
	for i := range rounds {
		roundResults[i] = rounds[i].Round
	}
	calibrationScore := averageScore(roundResults)
	stability := scoreStability(roundResults)
	var last RoundEvaluation
	biases := []BiasRecord{}
	human := HumanComparison{}
	if len(rounds) > 0 {
		last = rounds[len(rounds)-1]
		biases = detectBiases(last.Pairs, cfg.Thresholds)
		human = buildHumanComparison(rounds)
	}
	gate := buildGate(calibrationScore, stability, len(rounds), biases, cfg.Thresholds, cfg.Now)
	return Report{
		SchemaVersion:    SchemaVersion,
		Tool:             ToolName,
		GeneratedAt:      cfg.Now.Format(time.RFC3339),
		GoVersion:        runtime.Version(),
		StdlibOnly:       true,
		DataDir:          cfg.DataDir,
		MockBaseURL:      cfg.MockBaseURL,
		Thresholds:       cfg.Thresholds,
		Dataset:          stats,
		Rounds:           roundResults,
		CalibrationScore: calibrationScore,
		Stability:        stability,
		HumanComparison:  human,
		Biases:           biases,
		OrderSamples:     append([]Presentation(nil), last.Samples...),
		Gate:             gate,
		Outputs:          cfg.Outputs,
	}
}

func buildHumanComparison(rounds []RoundEvaluation) HumanComparison {
	last := rounds[len(rounds)-1]
	totalPairs := len(last.Pairs)
	totalPresentations := len(last.Samples)
	human := HumanComparison{
		TotalPairs:              totalPairs,
		TotalPresentations:      totalPresentations,
		RawAgreement:            round4(ratio(last.RawMatches, totalPresentations)),
		RawDeviationRate:        round4(1 - ratio(last.RawMatches, totalPresentations)),
		CalibratedAgreement:     round4(ratio(last.PairMatches, totalPairs)),
		CalibratedDeviationRate: round4(1 - ratio(last.PairMatches, totalPairs)),
	}
	for _, sample := range last.Samples {
		if sample.Order == "forward" {
			human.ForwardCount++
		} else {
			human.ReverseCount++
		}
	}

	probeSet := make(map[string]bool)
	rawByProbe := make(map[string]int)
	rawTotalByProbe := make(map[string]int)
	pairsByProbe := make(map[string]int)
	matchesByProbe := make(map[string]int)
	for _, pair := range last.Pairs {
		probe := pair.Pair.Probe
		probeSet[probe] = true
		pairsByProbe[probe]++
		if pair.Matches {
			matchesByProbe[probe]++
		}
		for _, sample := range []Presentation{pair.Forward, pair.Reverse} {
			rawTotalByProbe[probe]++
			if sample.RawMatchesHuman {
				rawByProbe[probe]++
			}
		}
	}
	for _, probe := range summaryProbeOrder(probeSet) {
		human.ProbeStats = append(human.ProbeStats, ProbeStat{
			Probe:                   probe,
			Pairs:                   pairsByProbe[probe],
			Presentations:           rawTotalByProbe[probe],
			RawAgreement:            round4(ratio(rawByProbe[probe], rawTotalByProbe[probe])),
			CalibratedPairAgreement: round4(ratio(matchesByProbe[probe], pairsByProbe[probe])),
		})
	}
	for _, pair := range last.Pairs {
		if pair.Matches {
			continue
		}
		human.ResidualDeviations = append(human.ResidualDeviations, ResidualDeviation{
			PairID:      pair.Pair.PairID,
			Probe:       pair.Pair.Probe,
			Source:      pair.Pair.Source,
			HumanWinner: pair.Pair.HumanWinnerContent,
			JudgeWinner: pair.Calibrated,
			Detail: fmt.Sprintf(
				"人工优胜候选为 %s，校准给出 %s",
				pair.Pair.HumanWinnerContent,
				pair.Calibrated,
			),
		})
	}
	return human
}

func buildGate(score, stability float64, rounds int, biases []BiasRecord, thresholds Thresholds, now time.Time) GateResult {
	biasTypes := make([]string, 0, len(biases))
	for _, bias := range biases {
		if bias.Detected {
			biasTypes = append(biasTypes, bias.Type)
		}
	}
	scoreReached := score >= thresholds.MinCalibrationScore
	stabilityReached := stability >= thresholds.MinStability
	roundsReached := rounds >= thresholds.MinRounds
	eligible := scoreReached && stabilityReached && roundsReached
	decision := "BLOCKED"
	reason := ""
	switch {
	case eligible:
		decision = "ALLOW"
		reason = "发布门禁放行：校准分数与稳定性均达到阈值。"
	case !scoreReached:
		reason = "发布门禁阻断：校准分数未达到阈值。"
	case !stabilityReached:
		reason = "发布门禁阻断：校准分数稳定性未达到阈值。"
	case !roundsReached:
		reason = "发布门禁阻断：校准轮数不足。"
	default:
		reason = "发布门禁阻断。"
	}
	return GateResult{
		Eligible:          eligible,
		Decision:          decision,
		Reason:            reason,
		RequiredScore:     thresholds.MinCalibrationScore,
		FinalScore:        score,
		ScoreReached:      scoreReached,
		Stability:         stability,
		RequiredStability: thresholds.MinStability,
		StabilityReached:  stabilityReached,
		Rounds:            rounds,
		RequiredRounds:    thresholds.MinRounds,
		RoundsReached:     roundsReached,
		BiasDetected:      biasTypes,
		EvaluatedAt:       now.Format(time.RFC3339),
	}
}

func averageScore(rounds []RoundResult) float64 {
	if len(rounds) == 0 {
		return 0
	}
	sum := 0.0
	for _, round := range rounds {
		sum += round.Score
	}
	return round4(sum / float64(len(rounds)))
}

func scoreStability(rounds []RoundResult) float64 {
	if len(rounds) < 2 {
		return 0
	}
	minScore, maxScore := rounds[0].Score, rounds[0].Score
	for _, round := range rounds[1:] {
		if round.Score < minScore {
			minScore = round.Score
		}
		if round.Score > maxScore {
			maxScore = round.Score
		}
	}
	stability := 1 - math.Abs(maxScore-minScore)
	if stability < 0 {
		return 0
	}
	return round4(stability)
}
