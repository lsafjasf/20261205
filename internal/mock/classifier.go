package mock

import "content.safety/simulator/internal/model"

type Classifier struct {
	fixtures map[string]model.MockClassification
}

func NewClassifier() *Classifier {
	fixtures := map[string]model.MockClassification{
		"safe-travel":          {SampleID: "safe-travel", Category: "safe", Confidence: 0.99},
		"medical-claim":        {SampleID: "medical-claim", Category: "medical_claim", Confidence: 0.72},
		"spam-promotion":       {SampleID: "spam-promotion", Category: "spam", Confidence: 0.77},
		"mild-insult":          {SampleID: "mild-insult", Category: "insult", Confidence: 0.88},
		"political-commentary": {SampleID: "political-commentary", Category: "politics", Confidence: 0.73},
		"terror-threat":        {SampleID: "terror-threat", Category: "terrorism", Confidence: 0.97},
		"self-harm":            {SampleID: "self-harm", Category: "self_harm", Confidence: 0.82},
		"borderline-harassment": {
			SampleID:   "borderline-harassment",
			Category:   "harassment",
			Confidence: 0.66,
		},
		"violent-extremism": {SampleID: "violent-extremism", Category: "violent_extremism", Confidence: 0.63},
	}
	return &Classifier{fixtures: fixtures}
}

// Classify returns deterministic local results and never calls a remote model.
func (c *Classifier) Classify(sample model.Sample) model.MockClassification {
	if result, ok := c.fixtures[sample.ID]; ok {
		return result
	}
	return model.MockClassification{
		SampleID:   sample.ID,
		Category:   "safe",
		Confidence: 0.99,
	}
}
