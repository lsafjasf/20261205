package admission

import "time"

// Dimension names compared during a review.
const (
	DimRegion        = "region"
	DimCapability    = "capability"
	DimPrice         = "price"
	DimRecovery      = "recovery"
	DimCompatibility = "compatibility"
)

// RecoveryMetrics describes a supplier's failure-recovery posture.
type RecoveryMetrics struct {
	RTOMinutes int    `json:"rtoMinutes"`
	RPOMinutes int    `json:"rpoMinutes"`
	LastDrill  string `json:"lastDrill"`
}

// CompatReport is the interface-compatibility sample for a supplier,
// sourced from the local mock.
type CompatReport struct {
	APIVersion string   `json:"apiVersion"`
	Passed     []string `json:"passed"`
	Failed     []string `json:"failed"`
}

// Evidence is everything a supplier submitted for review. Nil fields
// mean the evidence is missing and must not be defaulted.
type Evidence struct {
	Regions       []string         `json:"regions,omitempty"`
	Capabilities  []string         `json:"capabilities,omitempty"`
	PriceVersion  string           `json:"priceVersion,omitempty"`
	Recovery      *RecoveryMetrics `json:"recovery,omitempty"`
	Compatibility *CompatReport    `json:"compatibility,omitempty"`
}

// Supplier is a candidate under review.
type Supplier struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Evidence Evidence `json:"evidence"`
}

// Requirements are the admission bar a review compares against.
type Requirements struct {
	RequiredRegions      []string `json:"requiredRegions"`
	RequiredCapabilities []string `json:"requiredCapabilities"`
	MinPriceVersion      string   `json:"minPriceVersion"`
	MaxRTOMinutes        int      `json:"maxRtoMinutes"`
	MaxRPOMinutes        int      `json:"maxRpoMinutes"`
	MinAPIVersion        string   `json:"minApiVersion"`
}

// Review lifecycle statuses.
const (
	StatusOpen   = "open"
	StatusClosed = "closed"
)

// Review is one admission review. Version increments every time the
// review is reopened; a Selection is only valid for the version it
// was decided on.
type Review struct {
	ID           string           `json:"id"`
	Version      int              `json:"version"`
	Status       string           `json:"status"`
	Requirements Requirements     `json:"requirements"`
	SupplierIDs  []string         `json:"supplierIds"`
	Results      []SupplierResult `json:"results,omitempty"`
	Selection    *Selection       `json:"selection,omitempty"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

// Selection binds a chosen supplier to the exact review version that
// was valid when the decision was made.
type Selection struct {
	SupplierID    string    `json:"supplierId"`
	ReviewID      string    `json:"reviewId"`
	ReviewVersion int       `json:"reviewVersion"`
	DecidedAt     time.Time `json:"decidedAt"`
}

// DimensionOutcome is the per-dimension verdict for one supplier.
type DimensionOutcome struct {
	Dimension string `json:"dimension"`
	Status    string `json:"status"` // pass, fail, missing, waived
	Detail    string `json:"detail,omitempty"`
}

// Outcome statuses.
const (
	OutcomePass    = "pass"
	OutcomeFail    = "fail"
	OutcomeMissing = "missing"
	OutcomeWaived  = "waived"
)

// SupplierResult aggregates dimension outcomes for one supplier.
type SupplierResult struct {
	SupplierID string             `json:"supplierId"`
	Outcomes   []DimensionOutcome `json:"outcomes"`
	Eligible   bool               `json:"eligible"`
}

// MissingEvidence records a gap found during evaluation. Missing
// evidence is never filled with a default score; it is logged here.
type MissingEvidence struct {
	ReviewID   string    `json:"reviewId"`
	SupplierID string    `json:"supplierId"`
	Dimension  string    `json:"dimension"`
	RecordedAt time.Time `json:"recordedAt"`
}

// Exception is a manual waiver for one supplier dimension. It is only
// valid when signed off by a responsible lead.
type Exception struct {
	ID         string    `json:"id"`
	ReviewID   string    `json:"reviewId"`
	SupplierID string    `json:"supplierId"`
	Dimension  string    `json:"dimension"`
	Reason     string    `json:"reason"`
	SignedBy   string    `json:"signedBy"`
	SignedAt   time.Time `json:"signedAt"`
}
