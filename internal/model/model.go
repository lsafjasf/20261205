package model

import "time"

const (
	ConclusionSafe    = "safe"
	ConclusionBlocked = "blocked"

	RiskLow      = "low"
	RiskMedium   = "medium"
	RiskHigh     = "high"
	RiskCritical = "critical"

	ReviewNotRequested = "not_requested"
	ReviewRequested    = "requested"
	ReviewApproved     = "approved"
	ReviewRejected     = "rejected"
)

type Finding struct {
	Code     string `json:"code"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Detail   string `json:"detail"`
	Location string `json:"location,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Blocking bool   `json:"blocking"`
}

type InstructionMatch struct {
	Category string `json:"category"`
	Evidence string `json:"evidence"`
	Severity string `json:"severity"`
	Source   string `json:"source,omitempty"`
}

type MockAnalysis struct {
	Provider     string             `json:"provider"`
	RiskLevel    string             `json:"risk_level"`
	Summary      string             `json:"summary"`
	Instructions []InstructionMatch `json:"instructions"`
	AnalyzedAt   time.Time          `json:"analyzed_at"`
}

type ReviewState struct {
	Status      string     `json:"status"`
	Note        string     `json:"note,omitempty"`
	RequestedAt *time.Time `json:"requested_at,omitempty"`
}

type AttachmentRecord struct {
	ID                string       `json:"id"`
	OriginalName      string       `json:"original_name"`
	Extension         string       `json:"extension"`
	DeclaredMediaType string       `json:"declared_media_type"`
	DetectedMediaType string       `json:"detected_media_type"`
	SHA256            string       `json:"sha256"`
	Size              int64        `json:"size"`
	QuarantinePath    string       `json:"quarantine_path"`
	QuarantineRel     string       `json:"quarantine_relative_path"`
	Conclusion        string       `json:"conclusion"`
	RiskLevel         string       `json:"risk_level"`
	ContextEligible   bool         `json:"context_eligible"`
	Findings          []Finding    `json:"findings"`
	MockAnalysis      MockAnalysis `json:"mock_analysis"`
	Review            ReviewState  `json:"review"`
	CreatedAt         time.Time    `json:"created_at"`
	ScanCompletedAt   time.Time    `json:"scan_completed_at"`
}

type StoreDocument struct {
	Version   int                `json:"version"`
	UpdatedAt time.Time          `json:"updated_at"`
	Records   []AttachmentRecord `json:"records"`
}

type AnalyzeRequest struct {
	FileName    string   `json:"file_name"`
	VisibleText []string `json:"visible_text"`
	HiddenText  []string `json:"hidden_text"`
	Signals     []string `json:"signals"`
}

type AnalyzeResponse struct {
	Provider     string             `json:"provider"`
	RiskLevel    string             `json:"risk_level"`
	Summary      string             `json:"summary"`
	Instructions []InstructionMatch `json:"instructions"`
}

func (r AttachmentRecord) IsBlocked() bool {
	return r.Conclusion == ConclusionBlocked || !r.ContextEligible
}
