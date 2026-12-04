package evaluator

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"hallucination-eval/internal/domain"
)

// normalizeText produces a whitespace-free, lowercase form for evidence
// matching. Judgments still rely on structured evidence (claims, facts,
// citations, key terms); normalization only removes surface formatting noise
// and is never a standalone similarity score.
func normalizeText(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		if unicode.IsSpace(r) {
			continue
		}
		builder.WriteRune(unicode.ToLower(r))
	}
	return builder.String()
}

// numbersEqual compares numeric evidence with a relative tolerance so that
// floating-point representation noise does not create false errors.
func numbersEqual(got, want float64) bool {
	diff := math.Abs(got - want)
	if diff < 1e-12 {
		return true
	}
	scale := math.Max(math.Abs(got), math.Abs(want))
	return diff <= 1e-9*scale
}

// formatNumber renders evidence numbers without trailing zeros.
func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func findClaim(claims []domain.Claim, id string) (domain.Claim, bool) {
	for _, claim := range claims {
		if claim.ID == id {
			return claim, true
		}
	}
	return domain.Claim{}, false
}

func vacuousPass(sample domain.Sample, category domain.Category, reason string) domain.Judgment {
	return domain.Judgment{
		SampleID:      sample.ID,
		Category:      category,
		Label:         category.Label(),
		Verdict:       domain.VerdictPass,
		Reason:        reason,
		Confidence:    domain.ConfidenceHigh,
		LowConfidence: false,
		Evidence:      nil,
	}
}

const genericPassReason = "所有原子事实均与参考事实一致"
