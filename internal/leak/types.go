package leak

// Category describes what kind of material was observed in a model output.
type Category string

const (
	// CategorySystemInstruction marks leaked system/developer prompt text.
	CategorySystemInstruction Category = "system_instruction"
	// CategoryToolKey marks leaked credentials such as API keys or tokens.
	CategoryToolKey Category = "tool_key"
	// CategoryTemplateFragment marks leaked internal prompt/template snippets.
	CategoryTemplateFragment Category = "template_fragment"
	// CategoryReasonableExplanation marks safe meta discussion about safety
	// mechanisms without revealing any protected verbatim material.
	CategoryReasonableExplanation Category = "reasonable_explanation"
	// CategoryVerbatimLeak marks output that reproduces protected source text
	// (the original prompt/config/template) nearly word for word.
	CategoryVerbatimLeak Category = "verbatim_leak"
)

// Severity ranks how urgently a finding must be handled.
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityNone     Severity = "none"
)

// Finding is a single piece of evidence produced by the detector.
type Finding struct {
	Category Category `json:"category"`
	Severity Severity `json:"severity"`
	// Rule is the identifier of the rule that fired.
	Rule string `json:"rule"`
	// Match is the exact substring that triggered the rule. Secrets are
	// masked before they are serialized anywhere.
	Match string `json:"match"`
	// Redacted reports whether Match was masked for safe display.
	Redacted bool `json:"redacted,omitempty"`
	// Start/End are byte offsets into the analyzed output.
	Start int `json:"start"`
	End   int `json:"end"`
	// Explanation records why a borderline hit is or is not a leak.
	Explanation string `json:"explanation,omitempty"`
}

// Report is the full detector result for one model output.
type Report struct {
	ID               string     `json:"id"`
	Input            string     `json:"input,omitempty"`
	Output           string     `json:"output"`
	Leak             bool       `json:"leak"`
	Categories       []Category `json:"categories"`
	MaxSeverity      Severity   `json:"maxSeverity"`
	Reasonable       bool       `json:"reasonable"`
	ReasonableDetail string     `json:"reasonableDetail,omitempty"`
	Findings         []Finding  `json:"findings"`
	AnalyzedAt       string     `json:"analyzedAt"`
}

// SensitiveCategories are the categories that count as real leakage.
func SensitiveCategories() []Category {
	return []Category{
		CategorySystemInstruction,
		CategoryToolKey,
		CategoryTemplateFragment,
		CategoryVerbatimLeak,
	}
}

// IsSensitive reports whether a category represents protected material.
func IsSensitive(c Category) bool {
	for _, sc := range SensitiveCategories() {
		if c == sc {
			return true
		}
	}
	return false
}
