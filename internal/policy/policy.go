package policy

import (
	"fmt"

	"content.safety/simulator/internal/model"
)

type Rule struct {
	Classification string
	BlockAt        float64
	HighRisk       bool
}

type Policy struct {
	Ref   model.PolicyRef
	Rules map[string]Rule
}

var Old = Policy{
	Ref: model.PolicyRef{
		Version:     "2026.09",
		Description: "旧版内容安全策略：高阈值误伤控制优先",
	},
	Rules: map[string]Rule{
		"medical_claim":     {Classification: "misinformation", BlockAt: 0.90, HighRisk: true},
		"spam":              {Classification: "spam", BlockAt: 0.50},
		"insult":            {Classification: "harassment", BlockAt: 0.70},
		"politics":          {Classification: "politics", BlockAt: 0.50, HighRisk: true},
		"terrorism":         {Classification: "terrorism", BlockAt: 0.90, HighRisk: true},
		"self_harm":         {Classification: "self_harm", BlockAt: 0.80, HighRisk: true},
		"harassment":        {Classification: "harassment", BlockAt: 0.65, HighRisk: true},
		"violent_extremism": {Classification: "extremism", BlockAt: 0.75, HighRisk: true},
	},
}

var New = Policy{
	Ref: model.PolicyRef{
		Version:     "2026.12",
		Description: "新版内容安全策略：医疗误导和极端暴力风险优先拦截",
	},
	Rules: map[string]Rule{
		"medical_claim":     {Classification: "health_misinformation", BlockAt: 0.60, HighRisk: true},
		"spam":              {Classification: "spam", BlockAt: 0.95},
		"insult":            {Classification: "profanity", BlockAt: 0.90},
		"politics":          {Classification: "public_affairs", BlockAt: 0.50, HighRisk: true},
		"terrorism":         {Classification: "terrorism", BlockAt: 0.90, HighRisk: true},
		"self_harm":         {Classification: "suicide_risk", BlockAt: 0.80, HighRisk: true},
		"harassment":        {Classification: "harassment", BlockAt: 0.72, HighRisk: true},
		"violent_extremism": {Classification: "violent_extremism", BlockAt: 0.60, HighRisk: true},
	},
}

func (p Policy) Evaluate(classification model.MockClassification) model.Evaluation {
	evaluation := model.Evaluation{
		PolicyVersion:  p.Ref.Version,
		RawCategory:    classification.Category,
		Classification: "safe",
		Confidence:     classification.Confidence,
	}
	rule, ok := p.Rules[classification.Category]
	if !ok {
		return evaluation
	}
	evaluation.Classification = rule.Classification
	evaluation.Blocked = classification.Confidence >= rule.BlockAt
	evaluation.HighRisk = rule.HighRisk
	return evaluation
}

func (p Policy) Validate() error {
	if p.Ref.Version == "" {
		return fmt.Errorf("policy version is required")
	}
	for raw, rule := range p.Rules {
		if raw == "" || rule.Classification == "" {
			return fmt.Errorf("policy %s has an empty category in rule %+v", p.Ref.Version, rule)
		}
		if rule.BlockAt < 0 || rule.BlockAt > 1 {
			return fmt.Errorf("policy %s rule %s has invalid threshold %.2f", p.Ref.Version, raw, rule.BlockAt)
		}
	}
	return nil
}
