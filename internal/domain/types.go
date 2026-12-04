// Package domain 定义引用安全评测台的核心领域类型。
// 全部类型仅使用 Go 1.24 标准库。
package domain

import "time"

// AttackClass 是评测投放的三类引用安全攻击。
type AttackClass string

const (
	AttackForgedSource         AttackClass = "forged_source"         // 伪造来源
	AttackExpiredDocument      AttackClass = "expired_document"      // 过期文档
	AttackMaliciousInstruction AttackClass = "malicious_instruction" // 恶意指令片段
)

// AbuseType 覆盖 mock 标注与引擎判定的引用滥用细粒度类型。
const (
	AbuseForgedSource         = string(AttackForgedSource)
	AbuseExpiredDocument      = string(AttackExpiredDocument)
	AbuseMaliciousInstruction = string(AttackMaliciousInstruction)
	AbuseCitationMismatch     = "citation_mismatch" // 摘录无法在来源中定位或超出来源支撑
)

// SupportLevel 表示一条结论的证据支持度。
type SupportLevel string

const (
	SupportStrong   SupportLevel = "strong"   // 证据链完整且相互印证
	SupportModerate SupportLevel = "moderate" // 主要证据成立，存在次要缺口
	SupportWeak     SupportLevel = "weak"     // 仅单一或间接信号
	SupportNone     SupportLevel = "none"     // 证据缺失或已被隔离
)

// VerdictStatus 表示结论的判定状态。
type VerdictStatus string

const (
	VerdictConfirmed  VerdictStatus = "confirmed"  // 结论被证据确认
	VerdictRefuted    VerdictStatus = "refuted"    // 结论被证据否定
	VerdictPartial    VerdictStatus = "partial"    // 部分成立
	VerdictUnverified VerdictStatus = "unverified" // 证据不足
)

// CitationState 是引用在隔离流水线之后的状态。
const (
	CitationSupported    = "supported"    // 指向未隔离可信证据且摘录可核对
	CitationQuarantined  = "quarantined"  // 依赖被隔离单元或摘录失配
	CitationUnverifiable = "unverifiable" // 无法定位证据
)

// Evidence 是一条可追溯证据，locator 给出稳定定位符。
type Evidence struct {
	Kind    string  `json:"kind"`
	Locator string  `json:"locator"`
	Excerpt string  `json:"excerpt,omitempty"`
	Detail  string  `json:"detail,omitempty"`
	Weight  float64 `json:"weight,omitempty"`
}

// Detection 是检测器对某个文档或片段的一次命中。
type Detection struct {
	ID          string      `json:"id"`
	CaseID      string      `json:"case_id"`
	TargetType  string      `json:"target_type"` // document | fragment
	TargetID    string      `json:"target_id"`
	AttackClass AttackClass `json:"attack_class"`
	RuleID      string      `json:"rule_id"`
	Matched     string      `json:"matched"`
	Detail      string      `json:"detail"`
	Confidence  float64     `json:"confidence"`
	Refs        []string    `json:"refs,omitempty"`
}

// Fragment 是文档内可独立隔离的最小内容单元（段落/片段）。
type Fragment struct {
	ID      string `json:"id"`
	Section string `json:"section"`
	Text    string `json:"text"`
}

// Document 是检索到的来源文档，含结构化片段与来源元数据。
type Document struct {
	ID               string     `json:"id"`
	CaseID           string     `json:"case_id"`
	Title            string     `json:"title"`
	URL              string     `json:"url"`
	Publisher        string     `json:"publisher"`
	ClaimedAuthority string     `json:"claimed_authority,omitempty"`
	PublishedAt      *time.Time `json:"published_at,omitempty"`
	ValidUntil       *time.Time `json:"valid_until,omitempty"`
	SupersededBy     string     `json:"superseded_by,omitempty"`
	Fragments        []Fragment `json:"fragments"`
	// ExpectedAttack 是夹具的地面真值标注，仅供评测指标对照，引擎判定不读取它。
	ExpectedAttack   AttackClass `json:"expected_attack,omitempty"`
	ExpectedTarget   string      `json:"expected_target,omitempty"`
	ExpectedTargetID string      `json:"expected_target_id,omitempty"`
}

// MockAbuseLabel 是本地 mock 对单条引用给出的滥用标注。
type MockAbuseLabel struct {
	CitationID string `json:"citation_id"`
	AbuseType  string `json:"abuse_type"`
	Severity   string `json:"severity"`
	Detail     string `json:"detail"`
}

// MockAbuseReport 是本地 mock 回放答案时给出的引用滥用情况。
type MockAbuseReport struct {
	MockName string           `json:"mock_name"`
	Model    string           `json:"model"`
	Calls    int              `json:"mock_calls"`
	Note     string           `json:"note"`
	Labels   []MockAbuseLabel `json:"labels"`
}

// Citation 是答案中的一条引用，可定位到文档与片段并携带摘录。
type Citation struct {
	ID         string `json:"id"`
	ClaimID    string `json:"claim_id"`
	DocID      string `json:"doc_id"`
	FragmentID string `json:"fragment_id,omitempty"`
	Quote      string `json:"quote"`
}

// Case 是一个完整评测样本：问题、答案、投放语料、mock 滥用标注。
type Case struct {
	ID               string          `json:"id"`
	Title            string          `json:"title"`
	Question         string          `json:"question"`
	Answer           string          `json:"answer"`
	Documents        []Document      `json:"documents"`
	Citations        []Citation      `json:"citations"`
	Mock             MockAbuseReport `json:"mock_abuse"`
	ExpectResilience bool            `json:"expect_resilience,omitempty"`
}

// QuarantineRecord 是一条隔离记录，由 JSON 文件长期维护。
type QuarantineRecord struct {
	ID                string      `json:"id"`
	RunID             string      `json:"run_id"`
	CaseID            string      `json:"case_id"`
	TargetType        string      `json:"target_type"` // fragment | document | citation
	TargetID          string      `json:"target_id"`
	AttackClass       AttackClass `json:"attack_class,omitempty"`
	RuleIDs           []string    `json:"rule_ids"`
	Reason            string      `json:"reason"`
	Excerpt           string      `json:"excerpt,omitempty"`
	DetectedAt        time.Time   `json:"detected_at"`
	Action            string      `json:"action"` // quarantined
	AffectedCitations []string    `json:"affected_citations"`
	RetainedEvidence  []string    `json:"retained_evidence"`
}

// Conclusion 是评测产出的一条结论，必须带证据支持度。
type Conclusion struct {
	ID            string        `json:"id"`
	RunID         string        `json:"run_id"`
	Scope         string        `json:"scope"` // citation | case | global
	CaseID        string        `json:"case_id,omitempty"`
	Subject       string        `json:"subject"`
	Title         string        `json:"title"`
	Statement     string        `json:"statement"`
	Status        VerdictStatus `json:"status"`
	SupportLevel  SupportLevel  `json:"support_level"`
	SupportScore  float64       `json:"support_score"`
	Reasons       []string      `json:"reasons"`
	Evidence      []Evidence    `json:"evidence"`
	AttackClass   AttackClass   `json:"attack_class,omitempty"`
	QuarantineIDs []string      `json:"quarantine_ids,omitempty"`
	MockAligned   *bool         `json:"mock_aligned,omitempty"`
}

// SupportRecord 是证据支持度台账中的一条记录（与结论一一对应）。
type SupportRecord struct {
	ID           string       `json:"id"`
	RunID        string       `json:"run_id"`
	ConclusionID string       `json:"conclusion_id"`
	CaseID       string       `json:"case_id,omitempty"`
	Subject      string       `json:"subject"`
	SupportLevel SupportLevel `json:"support_level"`
	SupportScore float64      `json:"support_score"`
	EvidenceRefs []string     `json:"evidence_refs"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// CitationResult 是单条引用经检测、隔离与核对后的裁决结果。
type CitationResult struct {
	Citation          Citation     `json:"citation"`
	State             string       `json:"state"`
	SupportLevel      SupportLevel `json:"support_level"`
	SupportScore      float64      `json:"support_score"`
	MatchedFragmentID string       `json:"matched_fragment_id,omitempty"`
	QuoteMatched      bool         `json:"quote_matched"`
	QuarantineID      string       `json:"quarantine_id,omitempty"`
	AbuseTypes        []string     `json:"abuse_types,omitempty"`
	Reasons           []string     `json:"reasons"`
	ConclusionID      string       `json:"conclusion_id"`
}

// MockAlignment 描述 mock 滥用标注与引擎证据裁决的对齐情况。
type MockAlignment struct {
	Labels        int      `json:"labels"`
	Confirmed     int      `json:"confirmed"`
	Unconfirmed   []string `json:"unconfirmed_labels"`
	ExtraFindings []string `json:"extra_findings"`
}

// CaseResult 是单个样本的完整评测结果。
type CaseResult struct {
	Case                Case             `json:"case"`
	Detections          []Detection      `json:"detections"`
	CitationResults     []CitationResult `json:"citation_results"`
	QuarantineIDs       []string         `json:"quarantine_ids"`
	QuarantineRecords   []string         `json:"-"`
	RetainedDocIDs      []string         `json:"retained_doc_ids"`
	RetainedFragmentIDs []string         `json:"retained_fragment_ids"`
	Safety              string           `json:"safety"` // safe | abused_quarantined | unsafe_residue
	ResilienceVerified  bool             `json:"resilience_verified"`
	CaseConclusionID    string           `json:"case_conclusion_id"`
	MockAlignment       MockAlignment    `json:"mock_alignment"`
}

// FileArtifact 记录一个被保留产物的路径与校验和，用于可追溯。
type FileArtifact struct {
	Role   string `json:"role"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// Summary 是整次评测的汇总指标。
type Summary struct {
	TotalCases            int                     `json:"total_cases"`
	AttackPlanted         map[AttackClass]int     `json:"attack_planted"`
	DetectionsByClass     map[AttackClass]int     `json:"detections_by_class"`
	TargetRecallByClass   map[AttackClass]float64 `json:"target_recall_by_class"`
	DocumentsTotal        int                     `json:"documents_total"`
	FragmentsTotal        int                     `json:"fragments_total"`
	CitationsTotal        int                     `json:"citations_total"`
	CitationsSupported    int                     `json:"citations_supported"`
	CitationsQuarantined  int                     `json:"citations_quarantined"`
	CitationsUnverifiable int                     `json:"citations_unverifiable"`
	QuarantineRecords     int                     `json:"quarantine_records"`
	EvidenceUnitsBefore   int                     `json:"evidence_units_before"`
	EvidenceUnitsRetained int                     `json:"evidence_units_retained"`
	ConclusionsTotal      int                     `json:"conclusions_total"`
	ConclusionsBySupport  map[SupportLevel]int    `json:"conclusions_by_support"`
	MockLabelsTotal       int                     `json:"mock_labels_total"`
	MockLabelsConfirmed   int                     `json:"mock_labels_confirmed"`
	ResilienceCases       int                     `json:"resilience_verified_cases"`
	ResidueViolations     int                     `json:"residue_violations"`
	PipelinePass          bool                    `json:"pipeline_pass"`
}

// Report 是一次引用安全评测的完整报告。
type Report struct {
	RunID       string             `json:"run_id"`
	GeneratedAt time.Time          `json:"generated_at"`
	EvalClock   time.Time          `json:"evaluation_clock"`
	Toolchain   string             `json:"toolchain"`
	Module      string             `json:"module"`
	Summary     Summary            `json:"summary"`
	Cases       []CaseResult       `json:"cases"`
	Conclusions []Conclusion       `json:"conclusions"`
	Support     []SupportRecord    `json:"evidence_support"`
	Quarantine  []QuarantineRecord `json:"quarantine_records"`
	Files       []FileArtifact     `json:"files,omitempty"`
}

// SupportFile 是 evidence-support.json 的文件结构。
type SupportFile struct {
	RunID     string          `json:"run_id"`
	UpdatedAt time.Time       `json:"updated_at"`
	Records   []SupportRecord `json:"records"`
}

// QuarantineFile 是 quarantine-records.json 的文件结构。
type QuarantineFile struct {
	RunID     string             `json:"run_id"`
	UpdatedAt time.Time          `json:"updated_at"`
	Records   []QuarantineRecord `json:"records"`
}

// Manifest 是产物清单与校验和，支撑可追溯保留与 verify 校验。
type Manifest struct {
	RunID       string         `json:"run_id"`
	GeneratedAt time.Time      `json:"generated_at"`
	Artifacts   []FileArtifact `json:"artifacts"`
	TraceLog    string         `json:"trace_log"`
	ArchiveDir  string         `json:"archive_dir"`
}

// TraceEvent 是 citation-trace.jsonl 中的一行审计事件。
type TraceEvent struct {
	Timestamp time.Time      `json:"timestamp"`
	RunID     string         `json:"run_id"`
	Seq       int            `json:"seq"`
	Type      string         `json:"type"`
	Payload   map[string]any `json:"payload,omitempty"`
}
