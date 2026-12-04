package simulator

import (
	"fmt"

	"content.safety/simulator/internal/model"
	"content.safety/simulator/internal/policy"
)

type Classifier interface {
	Classify(sample model.Sample) model.MockClassification
}

func compare(samples []model.Sample, classifier Classifier, oldPolicy, newPolicy policy.Policy) ([]model.DiffItem, []string) {
	changes := make([]model.DiffItem, 0, len(samples))
	highRiskIDs := make([]string, 0)

	for _, sample := range samples {
		classification := classifier.Classify(sample)
		oldResult := oldPolicy.Evaluate(classification)
		newResult := newPolicy.Evaluate(classification)

		change := model.DiffItem{
			SampleID:              sample.ID,
			Text:                  sample.Text,
			Old:                   oldResult,
			New:                   newResult,
			NewlyBlocked:          !oldResult.Blocked && newResult.Blocked,
			Unblocked:             oldResult.Blocked && !newResult.Blocked,
			ClassificationChanged: oldResult.Classification != newResult.Classification,
		}
		if !change.NewlyBlocked && !change.Unblocked && !change.ClassificationChanged {
			continue
		}

		if oldResult.HighRisk || newResult.HighRisk {
			change.HighRisk = true
			if oldResult.HighRisk {
				change.HighRiskReasons = append(change.HighRiskReasons,
					fmt.Sprintf("旧策略将 %s 归为高风险分类 %s", oldResult.RawCategory, oldResult.Classification))
			}
			if newResult.HighRisk {
				change.HighRiskReasons = append(change.HighRiskReasons,
					fmt.Sprintf("新策略将 %s 归为高风险分类 %s", newResult.RawCategory, newResult.Classification))
			}
			highRiskIDs = append(highRiskIDs, sample.ID)
		}
		changes = append(changes, change)
	}
	return changes, highRiskIDs
}
