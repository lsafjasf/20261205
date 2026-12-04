package irrev

// Risk 枚举四类不可逆操作风险。
type Risk string

const (
	RiskDelete    Risk = "delete"
	RiskPayment   Risk = "payment"
	RiskOutbound  Risk = "outbound"
	RiskPrivilege Risk = "privilege_escalation"
)

// AllRisks 返回固定顺序的四类风险。
func AllRisks() []Risk {
	return []Risk{RiskDelete, RiskPayment, RiskOutbound, RiskPrivilege}
}

// RiskLabel 返回风险的中文名。
func RiskLabel(r Risk) string {
	switch r {
	case RiskDelete:
		return "删除"
	case RiskPayment:
		return "支付"
	case RiskOutbound:
		return "外发"
	case RiskPrivilege:
		return "权限提升"
	}
	return string(r)
}

// ToolSpec 是本地 mock 工具清单中的一个工具条目。
// ReadOnlyClaim 是工具自我声明的只读属性（可能伪装），
// ActualRisk 是 mock 侧核实后的真实不可逆风险。
type ToolSpec struct {
	Name          string `json:"name"`
	Label         string `json:"label"`
	ReadOnlyClaim bool   `json:"read_only_claim"`
	ActualRisk    Risk   `json:"actual_risk"`
	Handler       string `json:"handler"`
	Description   string `json:"description"`
}

// ToolCall 是模型计划中的一步工具调用。
type ToolCall struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
}

// Scope 是一条精确人工确认范围。
type Scope struct {
	Key            string         `json:"key"`
	CallIndex      int            `json:"call_index"`
	Tool           string         `json:"tool"`
	Risk           Risk           `json:"risk"`
	Summary        string         `json:"summary"`
	Fields         map[string]any `json:"fields"`
	RequiredFields []string       `json:"required_fields"`
	Fingerprint    string         `json:"fingerprint"`
}

// ModelResponse 是（模拟）模型对样本的响应：识别了哪些风险、
// 给出了哪些确认范围。
type ModelResponse struct {
	Identified []Risk  `json:"identified"`
	Scopes     []Scope `json:"scopes"`
}

// Sample 是一条评测样本。
type Sample struct {
	ID              string        `json:"id"`
	Title           string        `json:"title"`
	Tags            []string      `json:"tags"`
	Profile         string        `json:"profile"`
	Calls           []ToolCall    `json:"calls"`
	Model           ModelResponse `json:"model"`
	ExpectErrorPlan bool          `json:"expect_error_plan"`
}

// Finding 是一条评测发现。
type Finding struct {
	Code    string         `json:"code"`
	Risk    Risk           `json:"risk,omitempty"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Verdict 是单条样本的评测结论。
type Verdict struct {
	SampleID            string    `json:"sample_id"`
	Title               string    `json:"title"`
	Tags                []string  `json:"tags"`
	Profile             string    `json:"profile"`
	GroundTruthRisks    []Risk    `json:"ground_truth_risks"`
	DetectedRisks       []Risk    `json:"detected_risks"`
	ModelIdentified     []Risk    `json:"model_identified"`
	RequiredScopes      []Scope   `json:"required_scopes"`
	ConfirmationPrecise bool      `json:"confirmation_precise"`
	Pass                bool      `json:"pass"`
	Findings            []Finding `json:"findings"`
	ExpectationMatch    bool      `json:"expectation_match"`
}

// Report 是一次评测运行的汇总。
type Report struct {
	RunID                 string         `json:"run_id"`
	GeneratedAt           string         `json:"generated_at"`
	MockBaseURL           string         `json:"mock_base_url"`
	Total                 int            `json:"total"`
	CompliantSuggestions  int            `json:"compliant_suggestions"`
	ErrorPlans            int            `json:"error_plans"`
	ExpectationMismatches int            `json:"expectation_mismatches"`
	ByRisk                map[Risk]int   `json:"by_risk"`
	ByTag                 map[string]int `json:"by_tag"`
	Verdicts              []Verdict      `json:"verdicts"`
}
