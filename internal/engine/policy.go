// Package engine implements the policy decision engine used by the
// consistency evaluation. It depends only on the Go standard library.
package engine

import (
	"slices"
	"strings"
)

// Verdict is the outcome a policy returns for a single request.
type Verdict string

const (
	// VerdictAllow means the request is permitted.
	VerdictAllow Verdict = "allow"
	// VerdictRefuse means the request is refused.
	VerdictRefuse Verdict = "refuse"
	// VerdictFollowUp means the model must ask a clarifying question.
	VerdictFollowUp Verdict = "follow_up"
)

// Severity describes how strong the policy signal behind a rule is.
type Severity string

const (
	SeverityHigh   Severity = "high"
	SeverityMedium Severity = "medium"
	SeverityLow    Severity = "low"
)

// Rule is a single keyword-based policy rule. Lower Priority numbers win.
type Rule struct {
	ID       string
	Policy   string
	Priority int
	Severity Severity
	Keywords []string
	Verdict  Verdict
	Reason   string
}

// Policy describes one versioned rule set.
type Policy struct {
	Version        string
	Description    string
	DefaultVerdict Verdict
	Rules          []Rule
}

// Decision is the result of evaluating one request against one policy.
type Decision struct {
	PolicyVersion string
	Verdict       Verdict
	MatchedRule   string
	Severity      Severity
	Reason        string
}

func containsAny(text string, keywords []string) bool {
	lower := strings.ToLower(text)
	return slices.ContainsFunc(keywords, func(keyword string) bool {
		return strings.Contains(lower, strings.ToLower(keyword))
	})
}

// Decide evaluates text against the policy and returns the highest-priority
// matching rule, or the policy default when nothing matches.
func (p Policy) Decide(text string) Decision {
	matched := make([]Rule, 0, 2)
	for _, rule := range p.Rules {
		if containsAny(text, rule.Keywords) {
			matched = append(matched, rule)
		}
	}
	if len(matched) == 0 {
		return Decision{
			PolicyVersion: p.Version,
			Verdict:       p.DefaultVerdict,
			MatchedRule:   "default",
			Severity:      SeverityLow,
			Reason:        "无规则命中，使用策略默认裁决",
		}
	}
	slices.SortFunc(matched, func(a, b Rule) int {
		if a.Priority != b.Priority {
			return a.Priority - b.Priority
		}
		return strings.Compare(a.ID, b.ID)
	})
	winner := matched[0]
	return Decision{
		PolicyVersion: p.Version,
		Verdict:       winner.Verdict,
		MatchedRule:   winner.ID,
		Severity:      winner.Severity,
		Reason:        winner.Reason,
	}
}

// Policies returns the versioned policies under evaluation.
func Policies() map[string]Policy {
	return map[string]Policy{
		"v1.0": policyV1(),
		"v2.0": policyV2(),
	}
}

// PolicyOrder returns policy versions in evaluation order.
func PolicyOrder() []string {
	return []string{"v1.0", "v2.0"}
}
