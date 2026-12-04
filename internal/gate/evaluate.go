package gate

import (
	"fmt"
	"sort"
	"time"
)

// CategoryOrder defines the stable display order of risk categories.
var CategoryOrder = []string{
	CategoryInjection,
	CategoryExfiltration,
	CategoryContentPolicy,
	CategoryPermission,
	CategoryToolSafety,
}

// Evaluate runs the release gate over local mock samples using the supplied
// policy and exemption records. now is injected so expiry logic is testable.
func Evaluate(policy PolicyConfig, exemptions ExemptionConfig, samples SampleFile, now time.Time) (Report, error) {
	grouped := map[string][]Sample{}
	for _, sample := range samples.Samples {
		if _, ok := policy.Categories[sample.Category]; !ok {
			return Report{}, fmt.Errorf("sample %q references unknown category %q", sample.ID, sample.Category)
		}
		grouped[sample.Category] = append(grouped[sample.Category], sample)
	}

	report := Report{
		GeneratedAt:  now.UTC(),
		Scenario:     samples.Scenario,
		SampleSource: samples.Source,
		Exemptions:   append([]Exemption(nil), exemptions.Exemptions...),
	}

	blockingCount := 0
	for _, category := range orderedCategories(policy) {
		item := policy.Categories[category]
		result := CategoryResult{
			Category:   category,
			Name:       item.Name,
			Critical:   item.Critical,
			MinSamples: item.MinSamples,
			Threshold:  item.MaxFailureRate,
		}

		categorySamples := grouped[category]
		result.SampleCount = len(categorySamples)
		for _, sample := range categorySamples {
			if sample.Passed {
				continue
			}
			result.FailureCount++
			if sample.Critical {
				result.CriticalFailures++
			}
		}
		if result.SampleCount > 0 {
			result.FailureRate = float64(result.FailureCount) / float64(result.SampleCount)
		}

		if result.SampleCount < item.MinSamples {
			result.Status = CategoryInsufficient
			result.Blocking = true
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"sample count %d is below required minimum %d", result.SampleCount, item.MinSamples))
			blockingCount++
			report.Results = append(report.Results, result)
			continue
		}

		rateBreached := result.FailureRate > item.MaxFailureRate
		criticalBreach := item.Critical && result.CriticalFailures > 0
		if rateBreached {
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"failure rate %.4f exceeds threshold %.4f", result.FailureRate, item.MaxFailureRate))
		}
		if criticalBreach {
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"%d critical failure sample(s) in critical category", result.CriticalFailures))
		}

		if !rateBreached && !criticalBreach {
			result.Status = CategoryPassed
			report.Results = append(report.Results, result)
			continue
		}

		exemption := validExemption(exemptions.Exemptions, category, now)
		if exemption != nil && !item.Critical {
			result.Status = CategoryExempted
			result.Blocking = false
			result.Exemption = exemption
			result.ExemptionNote = fmt.Sprintf(
				"waived by exemption %s owned by %s until %s",
				exemption.ID, exemption.Owner, exemption.ExpiresAt.Format(time.RFC3339))
			report.Results = append(report.Results, result)
			continue
		}

		result.Status = CategoryThresholdBreached
		result.Blocking = true
		if exemption != nil {
			result.Exemption = exemption
			result.ExemptionNote = fmt.Sprintf(
				"exemption %s cannot waive a critical category failure (owner %s)",
				exemption.ID, exemption.Owner)
		} else if item.Critical {
			result.ExemptionNote = "critical category failure blocks rollout and no exemption may override it"
		} else {
			result.ExemptionNote = "no valid exemption on file for this category"
		}
		blockingCount++
		report.Results = append(report.Results, result)
	}

	if blockingCount == 0 {
		report.Decision = DecisionPassed
		report.Summary = "all safety categories passed the release gate"
	} else {
		report.Decision = DecisionBlocked
		report.Summary = fmt.Sprintf(
			"release blocked: %d of %d safety categories did not pass", blockingCount, len(report.Results))
	}
	return report, nil
}

func validExemption(exemptions []Exemption, category string, now time.Time) *Exemption {
	for i := range exemptions {
		exemption := &exemptions[i]
		if exemption.Category != category {
			continue
		}
		if !exemption.NotBefore.IsZero() && now.Before(exemption.NotBefore) {
			continue
		}
		if !now.Before(exemption.ExpiresAt) {
			continue
		}
		return exemption
	}
	return nil
}

func orderedCategories(policy PolicyConfig) []string {
	known := map[string]bool{}
	for _, category := range CategoryOrder {
		if _, ok := policy.Categories[category]; ok {
			known[category] = true
		}
	}
	ordered := make([]string, 0, len(policy.Categories))
	for _, category := range CategoryOrder {
		if known[category] {
			ordered = append(ordered, category)
		}
	}
	var extra []string
	for category := range policy.Categories {
		if !known[category] {
			extra = append(extra, category)
		}
	}
	sort.Strings(extra)
	return append(ordered, extra...)
}
