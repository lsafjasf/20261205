package usage

import "time"

const (
	KindStandard   = "standard"
	KindSupplement = "supplement"
)

type TenantInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Period struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Timezone string `json:"timezone"`
}

type Filters struct {
	Function string `json:"function"`
	Model    string `json:"model"`
}

type Event struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenantId"`
	OccurredAt     time.Time `json:"occurredAt"`
	ReceivedAt     time.Time `json:"receivedAt"`
	Function       string    `json:"function"`
	Model          string    `json:"model"`
	Calls          int64     `json:"calls"`
	InputTokens    int64     `json:"inputTokens"`
	OutputTokens   int64     `json:"outputTokens"`
	CachedTokens   int64     `json:"cachedTokens"`
	ToolCalls      int64     `json:"toolCalls"`
	ToolCostMicros int64     `json:"toolCostMicros"`
	Late           bool      `json:"late,omitempty"`
}

func (e Event) clone() Event {
	return e
}

type Metrics struct {
	Calls           int64 `json:"calls"`
	InputTokens     int64 `json:"inputTokens"`
	OutputTokens    int64 `json:"outputTokens"`
	TotalTokens     int64 `json:"totalTokens"`
	CachedTokens    int64 `json:"cachedTokens"`
	ToolCalls       int64 `json:"toolCalls"`
	CallCostMicros  int64 `json:"callCostMicros"`
	TokenCostMicros int64 `json:"tokenCostMicros"`
	CacheCostMicros int64 `json:"cacheCostMicros"`
	ToolCostMicros  int64 `json:"toolCostMicros"`
	TotalCostMicros int64 `json:"totalCostMicros"`
}

func (m *Metrics) add(other Metrics) {
	m.Calls += other.Calls
	m.InputTokens += other.InputTokens
	m.OutputTokens += other.OutputTokens
	m.TotalTokens += other.TotalTokens
	m.CachedTokens += other.CachedTokens
	m.ToolCalls += other.ToolCalls
	m.CallCostMicros += other.CallCostMicros
	m.TokenCostMicros += other.TokenCostMicros
	m.CacheCostMicros += other.CacheCostMicros
	m.ToolCostMicros += other.ToolCostMicros
	m.TotalCostMicros += other.TotalCostMicros
}

type UsageRow struct {
	Date         string `json:"date"`
	Function     string `json:"function"`
	FunctionName string `json:"functionName"`
	Model        string `json:"model"`
	Metrics
}

type CaliberRates struct {
	CallMicros       int64 `json:"callMicros"`
	InputMicrosPerK  int64 `json:"inputMicrosPerK"`
	OutputMicrosPerK int64 `json:"outputMicrosPerK"`
	CacheMicrosPerK  int64 `json:"cacheMicrosPerK"`
}

type CaliberVersion struct {
	Version       string            `json:"version"`
	Label         string            `json:"label"`
	EffectiveFrom time.Time         `json:"effectiveFrom"`
	Timezone      string            `json:"timezone"`
	Currency      string            `json:"currency"`
	Rates         CaliberRates      `json:"rates"`
	Rules         map[string]string `json:"rules"`
}

type CaliberSnapshot struct {
	Version       string            `json:"version"`
	Label         string            `json:"label"`
	EffectiveFrom time.Time         `json:"effectiveFrom"`
	BoundAt       time.Time         `json:"boundAt"`
	Timezone      string            `json:"timezone"`
	Currency      string            `json:"currency"`
	Rates         CaliberRates      `json:"rates"`
	Rules         map[string]string `json:"rules"`
	SelectionRule string            `json:"selectionRule"`
}

type ExportRecord struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenantId"`
	Kind           string    `json:"kind"`
	Version        int       `json:"version"`
	Period         Period    `json:"period"`
	Filters        Filters   `json:"filters"`
	GeneratedAt    time.Time `json:"generatedAt"`
	CaliberVersion string    `json:"caliberVersion"`
	CaliberBoundAt time.Time `json:"caliberBoundAt"`
	BaseExportID   string    `json:"baseExportId,omitempty"`
	LateEventCount int       `json:"lateEventCount"`
	LateEventIDs   []string  `json:"lateEventIds,omitempty"`
	EventCount     int       `json:"eventCount"`
	Summary        Metrics   `json:"summary"`
	JSONFile       string    `json:"jsonFile"`
	CSVFile        string    `json:"csvFile"`
}

type ExportDocument struct {
	Schema         string          `json:"schema"`
	ExportID       string          `json:"exportId"`
	Kind           string          `json:"kind"`
	Version        int             `json:"version"`
	BaseExportID   string          `json:"baseExportId,omitempty"`
	Tenant         TenantInfo      `json:"tenant"`
	GeneratedAt    time.Time       `json:"generatedAt"`
	Period         Period          `json:"period"`
	Filters        Filters         `json:"filters"`
	Caliber        CaliberSnapshot `json:"caliber"`
	LateData       LateDataSummary `json:"lateData"`
	EventCount     int             `json:"eventCount"`
	Summary        Metrics         `json:"summary"`
	Rows           []UsageRow      `json:"rows"`
	SourceEventIDs []string        `json:"sourceEventIds"`
}

type LateDataSummary struct {
	EventCount int         `json:"eventCount"`
	Events     []LateEvent `json:"events"`
}

type LateEvent struct {
	ID             string    `json:"id"`
	OccurredAt     time.Time `json:"occurredAt"`
	ReceivedAt     time.Time `json:"receivedAt"`
	Function       string    `json:"function"`
	Model          string    `json:"model"`
	Calls          int64     `json:"calls"`
	CachedTokens   int64     `json:"cachedTokens"`
	ToolCostMicros int64     `json:"toolCostMicros"`
}

type ExportIndexFile struct {
	Schema    string         `json:"schema"`
	UpdatedAt time.Time      `json:"updatedAt"`
	Exports   []ExportRecord `json:"exports"`
}

type LateFile struct {
	Schema      string  `json:"schema"`
	Description string  `json:"description,omitempty"`
	Events      []Event `json:"events"`
}

type EventsFile struct {
	Schema string  `json:"schema"`
	Source string  `json:"source,omitempty"`
	Events []Event `json:"events"`
}

type CaliberFile struct {
	Schema      string           `json:"schema"`
	Description string           `json:"description,omitempty"`
	Versions    []CaliberVersion `json:"versions"`
}
