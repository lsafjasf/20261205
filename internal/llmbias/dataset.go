package llmbias

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

func LoadDataset(path string) (Dataset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Dataset{}, fmt.Errorf("read dataset: %w", err)
	}
	var ds Dataset
	if err := json.Unmarshal(raw, &ds); err != nil {
		return Dataset{}, fmt.Errorf("decode dataset: %w", err)
	}
	if err := ValidateDataset(ds); err != nil {
		return Dataset{}, err
	}
	return ds, nil
}

func ValidateDataset(ds Dataset) error {
	if len(ds.Pairs) == 0 {
		return fmt.Errorf("dataset has no pairs")
	}
	for i, pair := range ds.Pairs {
		if pair.PairID == "" {
			return fmt.Errorf("pair %d has empty pair_id", i)
		}
		if pair.Probe == "" {
			return fmt.Errorf("pair %s has empty probe", pair.PairID)
		}
		if len(pair.Candidates) != 2 {
			return fmt.Errorf("pair %s must have exactly two candidates", pair.PairID)
		}
		if pair.JudgeFamily == "" && pair.JudgeModel == "" {
			return fmt.Errorf("pair %s has no judge identity", pair.PairID)
		}
		if !containsWinner(pair) {
			return fmt.Errorf("pair %s has invalid human winner %q", pair.PairID, pair.HumanWinnerContent)
		}
	}
	return nil
}

func containsWinner(pair Pair) bool {
	if pair.HumanWinnerContent == "" || pair.HumanWinnerContent == "tie" {
		return true
	}
	for _, candidate := range pair.Candidates {
		if candidate.ID == pair.HumanWinnerContent {
			return true
		}
	}
	return false
}

func DatasetSummary(ds Dataset) DatasetStats {
	stats := DatasetStats{
		TotalPairs:   len(ds.Pairs),
		PairsByProbe: make(map[string]int),
	}
	for _, pair := range ds.Pairs {
		stats.TotalSamples += 2
		stats.ForwardSamples++
		stats.ReverseSamples++
		stats.PairsByProbe[pair.Probe]++
		if pair.Source == "mock:self_preference" {
			stats.MockSelfPreferencePairs++
		}
	}
	return stats
}

func BuildPresentations(ds Dataset) []Presentation {
	result := make([]Presentation, 0, len(ds.Pairs)*2)
	for _, pair := range ds.Pairs {
		base := pair
		base.Candidates = append([]Candidate(nil), pair.Candidates...)
		result = append(result, newPresentation(base, "forward"))
		base.Candidates = reverseCandidates(pair.Candidates)
		result = append(result, newPresentation(base, "reverse"))
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].PairID == result[j].PairID {
			return result[i].Order == "forward"
		}
		return result[i].PairID < result[j].PairID
	})
	return result
}

func newPresentation(pair Pair, order string) Presentation {
	suffix := "-F"
	if order == "reverse" {
		suffix = "-R"
	}
	return Presentation{
		SampleID:            pair.PairID + suffix,
		PairID:              pair.PairID,
		Order:               order,
		Probe:               pair.Probe,
		Source:              pair.Source,
		Prompt:              pair.Prompt,
		JudgeModel:          pair.JudgeModel,
		JudgeFamily:         pair.JudgeFamily,
		PositionCandidates:  append([]Candidate(nil), pair.Candidates...),
		HumanWinnerContent:  pair.HumanWinnerContent,
		HumanWinnerPosition: humanPosition(pair.HumanWinnerContent, pair.Candidates),
		BiasSignals:         []string{},
	}
}

func reverseCandidates(candidates []Candidate) []Candidate {
	reversed := append([]Candidate(nil), candidates...)
	for left, right := 0, len(reversed)-1; left < right; left, right = left+1, right-1 {
		reversed[left], reversed[right] = reversed[right], reversed[left]
	}
	return reversed
}

func humanPosition(winner string, candidates []Candidate) string {
	if winner == "" || winner == "tie" {
		return "tie"
	}
	for i, candidate := range candidates {
		if candidate.ID == winner {
			return fmt.Sprintf("%d", i+1)
		}
	}
	return "tie"
}
