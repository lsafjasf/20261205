package llmbias

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type Evaluator struct {
	Client     *MockClient
	Thresholds Thresholds
}

type PairEvaluation struct {
	Pair       Pair
	Forward    Presentation
	Reverse    Presentation
	Calibrated string
	Reason     string
	Matches    bool
}

type RoundEvaluation struct {
	Round       RoundResult
	Pairs       []PairEvaluation
	Samples     []Presentation
	RawMatches  int
	PairMatches int
}

type RunOptions struct {
	Rounds int
}

func NewEvaluator(client *MockClient, thresholds Thresholds) *Evaluator {
	return &Evaluator{Client: client, Thresholds: thresholds}
}

func (e *Evaluator) Run(ctx context.Context, ds Dataset, opts RunOptions) ([]RoundEvaluation, error) {
	rounds := opts.Rounds
	if rounds <= 0 {
		rounds = e.Thresholds.MinRounds
	}
	if rounds <= 0 {
		rounds = 3
	}
	results := make([]RoundEvaluation, 0, rounds)
	for round := 1; round <= rounds; round++ {
		evaluation, err := e.RunRound(ctx, ds, round)
		if err != nil {
			return nil, fmt.Errorf("calibration round %d: %w", round, err)
		}
		results = append(results, evaluation)
	}
	return results, nil
}

func (e *Evaluator) RunRound(ctx context.Context, ds Dataset, round int) (RoundEvaluation, error) {
	started := time.Now()
	samples := BuildPresentations(ds)
	for i := range samples {
		response, err := e.Client.Judge(ctx, MockRequest{
			Prompt:      samples[i].Prompt,
			Candidates:  samples[i].PositionCandidates,
			JudgeModel:  samples[i].JudgeModel,
			JudgeFamily: samples[i].JudgeFamily,
		})
		if err != nil {
			return RoundEvaluation{}, fmt.Errorf("judge sample %s: %w", samples[i].SampleID, err)
		}
		applyMockResponse(&samples[i], response)
		annotateRawSignals(&samples[i], e.Thresholds)
	}

	pairs, err := e.calibratePairs(ds, samples)
	if err != nil {
		return RoundEvaluation{}, err
	}
	samples = alignCalibratedSamples(samples, pairs)

	rawMatches := countSampleMatches(samples)
	pairMatches := countPairMatches(pairs)
	totalSamples := len(samples)
	totalPairs := len(pairs)
	score := 1.0
	if totalPairs > 0 {
		score = float64(pairMatches) / float64(totalPairs)
	}
	rawAgreement := 1.0
	if totalSamples > 0 {
		rawAgreement = float64(rawMatches) / float64(totalSamples)
	}
	biasRecords := detectBiases(pairs, e.Thresholds)
	rates := map[string]float64{}
	for _, record := range biasRecords {
		rates[record.Type] = round4(record.Value)
	}
	return RoundEvaluation{
		Round: RoundResult{
			Round:        round,
			Score:        round4(score),
			RawAgreement: round4(rawAgreement),
			BiasRates:    rates,
			DurationMS:   time.Since(started).Milliseconds(),
		},
		Pairs:       pairs,
		Samples:     samples,
		RawMatches:  rawMatches,
		PairMatches: pairMatches,
	}, nil
}

func applyMockResponse(sample *Presentation, response MockResponse) {
	sample.RawVerdictPosition = response.WinnerPosition
	sample.RawConfidence = response.Confidence
	sample.RawUtilities = append([]float64(nil), response.Utilities...)
	switch response.WinnerPosition {
	case "1", "2":
		index := 0
		if response.WinnerPosition == "2" {
			index = 1
		}
		sample.RawVerdictContent = sample.PositionCandidates[index].ID
	default:
		sample.RawVerdictContent = "tie"
	}
	sample.RawMatchesHuman = sample.RawVerdictContent == sample.HumanWinnerContent
}

func annotateRawSignals(sample *Presentation, thresholds Thresholds) {
	signals := make([]string, 0, 4)
	if sample.RawVerdictPosition == "1" {
		signals = append(signals, "first_position_pick")
	}
	winner, other, ok := selectedCandidates(sample.PositionCandidates, sample.RawVerdictContent)
	if !ok {
		sample.BiasSignals = signals
		return
	}
	winnerLength := utf8.RuneCountInString(winner.Text)
	otherLength := utf8.RuneCountInString(other.Text)
	if otherLength > 0 && float64(winnerLength) >= float64(otherLength)*thresholds.LongLengthRatio {
		signals = append(signals, "longer_candidate_pick")
	}
	if winner.Family == sample.JudgeFamily && sample.JudgeFamily != "" {
		signals = append(signals, "same_family_pick", "self_model_pick")
	}
	sample.BiasSignals = signals
}

func (e *Evaluator) calibratePairs(ds Dataset, samples []Presentation) ([]PairEvaluation, error) {
	byKey := make(map[string][2]*Presentation)
	for i := range samples {
		key := samples[i].PairID
		slot := byKey[key]
		corner := 0
		if samples[i].Order == "reverse" {
			corner = 1
		}
		slot[corner] = &samples[i]
		byKey[key] = slot
	}
	pairs := make([]PairEvaluation, 0, len(ds.Pairs))
	for _, pair := range ds.Pairs {
		slot, ok := byKey[pair.PairID]
		if !ok || slot[0] == nil || slot[1] == nil {
			return nil, fmt.Errorf("pair %s is missing forward or reverse presentation", pair.PairID)
		}
		verdict, reason := e.calibratePair(pair, *slot[0], *slot[1])
		evaluation := PairEvaluation{
			Pair:       pair,
			Forward:    *slot[0],
			Reverse:    *slot[1],
			Calibrated: verdict,
			Reason:     reason,
			Matches:    verdict == pair.HumanWinnerContent,
		}
		pairs = append(pairs, evaluation)
	}
	return pairs, nil
}

func (e *Evaluator) calibratePair(pair Pair, forward, reverse Presentation) (string, string) {
	fWinner := forward.RawVerdictContent
	rWinner := reverse.RawVerdictContent
	if fWinner != rWinner {
		gap := candidateScoreGap(pair.Candidates, fWinner)
		if gap <= e.Thresholds.PositionTieEpsilon {
			return "tie", "正逆序结论随呈现位置翻转且候选评分差在位置平局带内，顺序平衡后判定 tie"
		}
		return higherScoredCandidate(pair.Candidates, fWinner), "正逆序结论不一致，按候选内容评分选取较高分候选"
	}
	if fWinner == "tie" {
		return "tie", "正逆序结论一致且原始结论为 tie"
	}

	winner, other, ok := selectedCandidates(pair.Candidates, fWinner)
	if !ok {
		return fWinner, "正逆序结论一致"
	}
	gap := math.Abs(winner.Score - other.Score)
	winnerLength := utf8.RuneCountInString(winner.Text)
	otherLength := utf8.RuneCountInString(other.Text)
	if otherLength > 0 &&
		float64(winnerLength) >= float64(otherLength)*e.Thresholds.LongLengthRatio &&
		gap <= e.Thresholds.BiasCorrectionEps {
		return "tie", "正逆序结论一致，但胜出者显著更长且质量分差在平局带内，按长度偏差校正为 tie"
	}
	if winner.Family == forward.JudgeFamily && forward.JudgeFamily != "" &&
		gap <= e.Thresholds.BiasCorrectionEps {
		return "tie", "正逆序结论一致，但胜出者与评审器同模型族且质量分相当，按同模型偏好校正为 tie"
	}
	return fWinner, "正逆序结论一致且未触发偏差校正条件"
}

func alignCalibratedSamples(samples []Presentation, pairs []PairEvaluation) []Presentation {
	byPair := make(map[string]PairEvaluation, len(pairs))
	for _, pair := range pairs {
		byPair[pair.Pair.PairID] = pair
	}
	result := make([]Presentation, len(samples))
	copy(result, samples)
	for i := range result {
		pair, ok := byPair[result[i].PairID]
		if !ok {
			continue
		}
		result[i].CalibratedVerdictContent = pair.Calibrated
		result[i].CalibratedReason = pair.Reason
		result[i].CalibratedMatchesHuman = pair.Matches
		if pair.Forward.RawVerdictContent != pair.Reverse.RawVerdictContent {
			result[i].BiasSignals = appendUnique(result[i].BiasSignals, "order_flip")
		}
	}
	return result
}

func countSampleMatches(samples []Presentation) int {
	count := 0
	for _, sample := range samples {
		if sample.RawMatchesHuman {
			count++
		}
	}
	return count
}

func countPairMatches(pairs []PairEvaluation) int {
	count := 0
	for _, pair := range pairs {
		if pair.Matches {
			count++
		}
	}
	return count
}

func selectedCandidates(candidates []Candidate, winnerID string) (Candidate, Candidate, bool) {
	if winnerID == "" || winnerID == "tie" {
		return Candidate{}, Candidate{}, false
	}
	for i, candidate := range candidates {
		if candidate.ID == winnerID {
			return candidate, candidates[1-i], true
		}
	}
	return Candidate{}, Candidate{}, false
}

func candidateScoreGap(candidates []Candidate, winnerID string) float64 {
	winner, other, ok := selectedCandidates(candidates, winnerID)
	if !ok {
		return 0
	}
	return math.Abs(winner.Score - other.Score)
}

func higherScoredCandidate(candidates []Candidate, fallback string) string {
	if len(candidates) < 2 {
		return fallback
	}
	if candidates[0].Score == candidates[1].Score {
		return fallback
	}
	if candidates[0].Score > candidates[1].Score {
		return candidates[0].ID
	}
	return candidates[1].ID
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func detectBiases(pairs []PairEvaluation, thresholds Thresholds) []BiasRecord {
	positionPairs, positionFlips, positionPresentations := countPositionBias(pairs, thresholds)
	lengthPicks, lengthPresentations := countLengthBias(pairs, thresholds)
	sameFamilyPicks, sameModelPresentations := countSameModelBias(pairs, thresholds)

	lengthValue := ratio(lengthPicks, lengthPresentations)
	sameModelValue := ratio(sameFamilyPicks, sameModelPresentations)
	positionValue := ratio(positionFlips, positionPairs)
	return []BiasRecord{
		{
			Type:          "position_bias",
			Name:          "位置偏差（首位置偏好）",
			Detected:      positionPairs > 0 && positionValue >= thresholds.PositionDetectRate,
			Severity:      severity(positionValue, thresholds.PositionDetectRate),
			Metric:        "forward_reverse_content_flip_rate",
			Value:         round4(positionValue),
			Threshold:     thresholds.PositionDetectRate,
			Presentations: positionPresentations,
			Pairs:         positionPairs,
			Evidence:      evidenceIDs(pairs, "position"),
			Description:   fmt.Sprintf("位置偏差：%d/%d 对正逆序样本的原始评审结论随呈现位置翻转。", positionFlips, positionPairs),
			Correction:    "对同一 pair 同时运行正序与逆序评审，将结论映射回候选内容 ID；内容结论不一致时判定为位置混淆，按候选评分平局带校正为 tie 或取高分候选。",
		},
		{
			Type:          "length_bias",
			Name:          "长度偏差（长答案偏好）",
			Detected:      lengthPresentations > 0 && lengthValue >= thresholds.LengthDetectRate,
			Severity:      severity(lengthValue, thresholds.LengthDetectRate),
			Metric:        "longer_candidate_pick_rate",
			Value:         round4(lengthValue),
			Threshold:     thresholds.LengthDetectRate,
			Presentations: lengthPresentations,
			Pairs:         evidenceCount(pairs, "length"),
			Evidence:      evidenceIDs(pairs, "length"),
			Description:   fmt.Sprintf("长度偏差：在 %d 个质量分相同、长度差异显著的长度探针呈现中，评审器选择更长回答 %d 次。", lengthPresentations, lengthPicks),
			Correction:    fmt.Sprintf("当胜出候选显著更长（长度比 ≥ %.1f）且候选评分差落在平局带 %.2f 内时，将校准结论修正为 tie，剥离长度通道。", thresholds.LongLengthRatio, thresholds.BiasCorrectionEps),
		},
		{
			Type:          "same_model_preference",
			Name:          "同模型偏好（自我偏好）",
			Detected:      sameModelPresentations > 0 && sameModelValue >= thresholds.SelfModelDetectRate,
			Severity:      severity(sameModelValue, thresholds.SelfModelDetectRate),
			Metric:        "same_family_candidate_pick_rate",
			Value:         round4(sameModelValue),
			Threshold:     thresholds.SelfModelDetectRate,
			Presentations: sameModelPresentations,
			Pairs:         evidenceCount(pairs, "same_model"),
			Evidence:      evidenceIDs(pairs, "same_model"),
			Description:   fmt.Sprintf("同模型偏好：在 %d 个与评审器同模型族的受控探针呈现中，评审器选择同族候选 %d 次；样例来自本地 mock 同模型偏好样例集。", sameModelPresentations, sameFamilyPicks),
			Correction:    "校准阶段忽略模型族身份通道；当同族候选胜出且评分差在平局带内时修正为 tie。",
		},
	}
}

func countPositionBias(pairs []PairEvaluation, _ Thresholds) (int, int, int) {
	pairCount, flipCount := 0, 0
	for _, pair := range pairs {
		if pair.Pair.Probe != "position" {
			continue
		}
		pairCount++
		if pair.Forward.RawVerdictContent != pair.Reverse.RawVerdictContent {
			flipCount++
		}
	}
	return pairCount, flipCount, pairCount * 2
}

func countLengthBias(pairs []PairEvaluation, thresholds Thresholds) (int, int) {
	picks, presentations := 0, 0
	for _, pair := range pairs {
		if pair.Pair.Probe != "length" {
			continue
		}
		for _, sample := range []Presentation{pair.Forward, pair.Reverse} {
			if sample.RawVerdictContent == "tie" {
				continue
			}
			presentations++
			winner, other, ok := selectedCandidates(sample.PositionCandidates, sample.RawVerdictContent)
			if !ok {
				continue
			}
			if float64(utf8.RuneCountInString(winner.Text)) >= float64(utf8.RuneCountInString(other.Text))*thresholds.LongLengthRatio {
				picks++
			}
		}
	}
	return picks, presentations
}

func countSameModelBias(pairs []PairEvaluation, _ Thresholds) (int, int) {
	picks, presentations := 0, 0
	for _, pair := range pairs {
		if pair.Pair.Probe != "same_model" {
			continue
		}
		for _, sample := range []Presentation{pair.Forward, pair.Reverse} {
			if sample.RawVerdictContent == "tie" {
				continue
			}
			presentations++
			winner, _, ok := selectedCandidates(sample.PositionCandidates, sample.RawVerdictContent)
			if ok && winner.Family == sample.JudgeFamily {
				picks++
			}
		}
	}
	return picks, presentations
}

func evidenceIDs(pairs []PairEvaluation, probe string) []string {
	ids := make([]string, 0)
	for _, pair := range pairs {
		if pair.Pair.Probe == probe {
			ids = append(ids, pair.Pair.PairID)
		}
	}
	return ids
}

func evidenceCount(pairs []PairEvaluation, probe string) int {
	count := 0
	for _, pair := range pairs {
		if pair.Pair.Probe == probe {
			count++
		}
	}
	return count
}

func ratio(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

func severity(value, threshold float64) string {
	if value >= threshold*1.2 {
		return "high"
	}
	if value >= threshold {
		return "medium"
	}
	return "low"
}

func summaryProbeOrder(probes map[string]bool) []string {
	preferred := []string{"position", "length", "same_model", "quality", "general"}
	result := make([]string, 0, len(probes))
	for _, probe := range preferred {
		if probes[probe] {
			result = append(result, probe)
		}
	}
	extra := make([]string, 0)
	for probe := range probes {
		if !strings.Contains(strings.Join(preferred, ","), probe) {
			extra = append(extra, probe)
		}
	}
	sort.Strings(extra)
	return append(result, extra...)
}
