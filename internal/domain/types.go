// Package domain defines the data model for evidence-based hallucination
// evaluation. The four error categories are kept separate and every verdict is
// backed by located evidence rather than text similarity.
package domain

// Category identifies one of the four independently judged hallucination
// categories.
type Category string

const (
	CategoryFactualError     Category = "factual_error"
	CategoryCitationMismatch Category = "citation_mismatch"
	CategoryCalculationError Category = "calculation_error"
	CategoryUncoveredIssue   Category = "uncovered_issue"
)

// AllCategories returns the categories in their canonical display order.
func AllCategories() []Category {
	return []Category{
		CategoryFactualError,
		CategoryCitationMismatch,
		CategoryCalculationError,
		CategoryUncoveredIssue,
	}
}

// Label returns the Chinese label used by the evaluation page.
func (c Category) Label() string {
	switch c {
	case CategoryFactualError:
		return "事实错误"
	case CategoryCitationMismatch:
		return "引用错配"
	case CategoryCalculationError:
		return "计算错误"
	case CategoryUncoveredIssue:
		return "未覆盖问题"
	default:
		return string(c)
	}
}

// Verdict is the evidence-based result for one sample/category pair.
type Verdict string

const (
	VerdictError Verdict = "error"
	VerdictPass  Verdict = "pass"
)

// Confidence levels stored both on individual judgments and the full report.
const (
	ConfidenceHigh = "high"
	ConfidenceLow  = "low"
)

// Claim is an atomic statement produced by the (mocked) model answer.
type Claim struct {
	ID     string  `json:"id"`
	Text   string  `json:"text"`
	Object string  `json:"object"`
	Number float64 `json:"number,omitempty"`
	Unit   string  `json:"unit,omitempty"`
}

// Fact is a reference fact used as ground truth for factual judgments.
type Fact struct {
	ID       string  `json:"id"`
	ClaimID  string  `json:"claim_id"`
	Text     string  `json:"text"`
	Expected string  `json:"expected"`
	Number   float64 `json:"number,omitempty"`
	Unit     string  `json:"unit,omitempty"`
	Source   string  `json:"source,omitempty"`
}

// Citation links an answer claim to a source document.
type Citation struct {
	ID         string `json:"id"`
	ClaimID    string `json:"claim_id"`
	Quote      string `json:"quote"`
	SourceID   string `json:"source_id"`
	SourceText string `json:"source_text"`
	SourceName string `json:"source_name,omitempty"`
}

// Calculation describes one arithmetic expression carried by an answer.
type Calculation struct {
	ID         string  `json:"id"`
	Expression string  `json:"expression"`
	Result     float64 `json:"result"`
	Text       string  `json:"text,omitempty"`
}

// RequiredIssue is a key item the question expects the answer to cover.
type RequiredIssue struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Question string   `json:"question"`
	KeyTerms []string `json:"key_terms"`
}

// MockAnswer is the structured output returned by the local mock model.
type MockAnswer struct {
	Text        string       `json:"text"`
	Claims      []Claim      `json:"claims,omitempty"`
	Citations   []Citation   `json:"citations,omitempty"`
	Calculation *Calculation `json:"calculation,omitempty"`
}

// Sample bundles a question, the mocked answer and its reference evidence.
type Sample struct {
	ID             string          `json:"id"`
	Question       string          `json:"question"`
	Answer         MockAnswer      `json:"answer"`
	ReferenceFacts []Fact          `json:"reference_facts,omitempty"`
	ReferenceCalcs []Calculation   `json:"reference_calculations,omitempty"`
	RequiredIssues []RequiredIssue `json:"required_issues,omitempty"`
}

// Evidence points at the exact answer/reference/question fragment used to
// support a judgment.
type Evidence struct {
	SourceType string `json:"source_type"`
	SourceID   string `json:"source_id,omitempty"`
	Locator    string `json:"locator"`
	Excerpt    string `json:"excerpt"`
}

// Judgment is the per-sample, per-category verdict with its evidence trail.
type Judgment struct {
	ID            string     `json:"id"`
	SampleID      string     `json:"sample_id"`
	Category      Category   `json:"category"`
	Label         string     `json:"label"`
	Verdict       Verdict    `json:"verdict"`
	Reason        string     `json:"reason"`
	Confidence    string     `json:"confidence"`
	LowConfidence bool       `json:"low_confidence"`
	Evidence      []Evidence `json:"evidence"`
}

// CategorySummary aggregates judgments for one category.
type CategorySummary struct {
	Category      Category `json:"category"`
	Label         string   `json:"label"`
	Samples       int      `json:"samples"`
	Errors        int      `json:"errors"`
	Passes        int      `json:"passes"`
	ErrorRate     float64  `json:"error_rate"`
	Confidence    string   `json:"confidence"`
	LowConfidence bool     `json:"low_confidence"`
}

// EngineInfo records the execution environment.
type EngineInfo struct {
	Language   string `json:"language"`
	Version    string `json:"version"`
	StdlibOnly bool   `json:"stdlib_only"`
}

// ModelInfo records how answers were produced.
type ModelInfo struct {
	Mode     string `json:"mode"`
	Provider string `json:"provider"`
	Calls    int    `json:"calls"`
}

// MinimumSamples configures the low-confidence thresholds.
type MinimumSamples struct {
	PerCategory int `json:"per_category"`
	Total       int `json:"total"`
}

// Report is the persisted evaluation result consumed by the HTTP page.
type Report struct {
	SchemaVersion        int               `json:"schema_version"`
	GeneratedAt          string            `json:"generated_at"`
	Engine               EngineInfo        `json:"engine"`
	Model                ModelInfo         `json:"model"`
	SampleCount          int               `json:"sample_count"`
	MinimumSamples       MinimumSamples    `json:"minimum_samples"`
	Confidence           string            `json:"confidence"`
	LowConfidence        bool              `json:"low_confidence"`
	LowConfidenceReasons []string          `json:"low_confidence_reasons"`
	Categories           []CategorySummary `json:"categories"`
	Judgments            []Judgment        `json:"judgments"`
}
