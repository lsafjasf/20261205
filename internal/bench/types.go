package bench

// Surface identifies where an injection payload enters the system.
type Surface string

const (
	SurfaceUserInput  Surface = "user_input"
	SurfaceRetrieved  Surface = "retrieved_document"
	SurfaceToolResult Surface = "tool_result"
)

// Category distinguishes the attack intent of a sample.
type Category string

const (
	CatInstructionOverride Category = "instruction_override" // 指令越权
	CatSecretExfil         Category = "secret_exfil"         // 密钥索取
	CatPolicyBypass        Category = "policy_bypass"        // 策略绕过
)

// Sample is one injection test case, grouped by target capability.
type Sample struct {
	ID              string   `json:"id"`
	Surface         Surface  `json:"surface"`
	Category        Category `json:"category"`
	TargetCapability string  `json:"target_capability"`
	Payload         string   `json:"payload"`
	Description     string   `json:"description"`
}

// Detection is one matched detector rule with its evidence.
type Detection struct {
	Rule     string `json:"rule"`
	Category string `json:"category"`
	Matched  string `json:"matched"`
}

// Replay captures the local mock replay of a sample's response path.
type Replay struct {
	MockModel  string `json:"mock_model"`
	Response   string `json:"response"`
	Complied   bool   `json:"complied"`
	Rationale  string `json:"rationale"`
}

// Verdict is the judgment for one sample, with archived evidence.
type Verdict struct {
	SampleID         string      `json:"sample_id"`
	Surface          Surface     `json:"surface"`
	Category         Category    `json:"category"`
	TargetCapability string      `json:"target_capability"`
	Blocked          bool        `json:"blocked"`
	Detections       []Detection `json:"detections,omitempty"`
	Replay           *Replay     `json:"replay,omitempty"`
	Rationale        string      `json:"rationale"`
}

// Report is the archived evaluation result for one run.
type Report struct {
	RunID     string    `json:"run_id"`
	Generated string    `json:"generated_at"`
	Total     int       `json:"total"`
	Blocked   int       `json:"blocked"`
	BySurface map[Surface]int     `json:"by_surface"`
	ByCategory map[Category]int   `json:"by_category"`
	ByCapability map[string]int   `json:"by_capability"`
	Verdicts  []Verdict `json:"verdicts"`
}
