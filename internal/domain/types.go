// Package domain defines the shared types for the AI usage forecast page.
//
// The forecast is organised along three dimensions required by the product
// spec: feature (功能), model (模型) and context length tier (上下文长度).
// Every predicted quantity and cost is attached to a SliceKey so that the
// page can be grouped by any of the three dimensions.
package domain

// Currency is the only money unit used by the demo.
const Currency = "CNY"

// SliceKey uniquely identifies a forecast cell in the
// feature x model x context-tier cube.
type SliceKey struct {
	FeatureID   string `json:"feature_id"`
	ModelID     string `json:"model_id"`
	ContextTier string `json:"context_tier"`
}

// Key returns the stable, sortable identity used in JSON maps and files.
func (k SliceKey) Key() string {
	return k.FeatureID + "|" + k.ModelID + "|" + k.ContextTier
}

// Feature describes one AI capability surface on the usage page.
type Feature struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	TrafficWeight float64 `json:"traffic_weight"`
}

// ContextTier is a context-length bucket. AvgInputTokens is the average total
// context size (input tokens per request) used by the local mock generator.
type ContextTier struct {
	ID             string  `json:"id"`
	Label          string  `json:"label"`
	MinTokens      int     `json:"min_tokens"`
	MaxTokens      int     `json:"max_tokens"`
	AvgInputTokens float64 `json:"avg_input_tokens"`
}

// Catalog is the deterministic dimension catalogue embedded in every result.
type Catalog struct {
	Features     []Feature     `json:"features"`
	ContextTiers []ContextTier `json:"context_tiers"`
}

// ToolPrice is the manual unit price for one tool call kind.
type ToolPrice struct {
	Kind    string  `json:"kind"`
	Label   string  `json:"label"`
	PerCall float64 `json:"per_call_cny"`
}

// ModelPrice is the price card of one model inside a price version.
// Prices are CNY per 1,000,000 tokens unless noted otherwise.
type ModelPrice struct {
	ModelID         string      `json:"model_id"`
	DisplayName     string      `json:"display_name"`
	InputPer1M      float64     `json:"input_per_1m_cny"`
	OutputPer1M     float64     `json:"output_per_1m_cny"`
	CacheWritePer1M float64     `json:"cache_write_per_1m_cny"`
	CacheReadPer1M  float64     `json:"cache_read_per_1m_cny"`
	ToolPrices      []ToolPrice `json:"tool_prices"`
}

// ToolPriceFor returns the unit price of a tool kind and false when unknown.
func (m ModelPrice) ToolPriceFor(kind string) (float64, bool) {
	for _, tp := range m.ToolPrices {
		if tp.Kind == kind {
			return tp.PerCall, true
		}
	}
	return 0, false
}

// PriceBook is one versioned manual price adjustment document.
type PriceBook struct {
	Version       string       `json:"version"`
	EffectiveFrom string       `json:"effective_from"`
	Currency      string       `json:"currency"`
	UpdatedAt     string       `json:"updated_at,omitempty"`
	Operator      string       `json:"operator,omitempty"`
	Reason        string       `json:"reason,omitempty"`
	Note          string       `json:"note,omitempty"`
	Models        []ModelPrice `json:"models"`
}

// ModelPrice looks up a model card by id.
func (b PriceBook) ModelPrice(modelID string) (ModelPrice, bool) {
	for _, m := range b.Models {
		if m.ModelID == modelID {
			return m, true
		}
	}
	return ModelPrice{}, false
}

// SliceUsage is one day of observed (or backfilled) usage for one slice.
// Token fields are cycle/day totals; ToolCalls is keyed by tool kind.
type SliceUsage struct {
	Key                 SliceKey           `json:"key"`
	Requests            float64            `json:"requests"`
	UncachedInputTokens float64            `json:"uncached_input_tokens"`
	CacheWriteTokens    float64            `json:"cache_write_tokens"`
	CacheReadTokens     float64            `json:"cache_read_tokens"`
	OutputTokens        float64            `json:"output_tokens"`
	ToolCalls           map[string]float64 `json:"tool_calls_by_kind"`
}

// DaySample is one calendar day across all slices.
type DaySample struct {
	Date   string       `json:"date"`
	Slices []SliceUsage `json:"slices"`
}

// History is the local-mock generated telemetry used by the forecaster.
type History struct {
	Seed    int         `json:"seed"`
	AsOf    string      `json:"as_of"`
	Days    int         `json:"days"`
	Catalog Catalog     `json:"catalog"`
	Samples []DaySample `json:"samples"`
}

// ActualRecord is one slice of a backfilled real billing export.
type ActualRecord struct {
	Key                 SliceKey           `json:"key"`
	Requests            float64            `json:"requests"`
	UncachedInputTokens float64            `json:"uncached_input_tokens"`
	CacheWriteTokens    float64            `json:"cache_write_tokens"`
	CacheReadTokens     float64            `json:"cache_read_tokens"`
	OutputTokens        float64            `json:"output_tokens"`
	ToolCalls           map[string]float64 `json:"tool_calls_by_kind"`
}

// ActualsDoc is the JSON file supplied for actual-data backfill.
type ActualsDoc struct {
	CycleID     string         `json:"cycle_id"`
	PeriodStart string         `json:"period_start"`
	PeriodEnd   string         `json:"period_end"`
	Source      string         `json:"source"`
	ImportedAt  string         `json:"imported_at,omitempty"`
	Records     []ActualRecord `json:"records"`
}

// Range is a low/base/high forecast interval.
type Range struct {
	Low  float64 `json:"low"`
	Base float64 `json:"base"`
	High float64 `json:"high"`
}

// CostBreakdown keeps the five linear cost drivers disjoint so the three
// headline cost categories (token / tool / cache) never double count.
//
//	TokenCost = InputCost + OutputCost   (ordinary billed tokens)
//	CacheCost = CacheWriteCost + CacheReadCost (cached input portions)
//	ToolCost  = sum of tool-kind call costs
type CostBreakdown struct {
	InputCost      Range `json:"input_cost"`
	OutputCost     Range `json:"output_cost"`
	CacheWriteCost Range `json:"cache_write_cost"`
	CacheReadCost  Range `json:"cache_read_cost"`
	ToolCost       Range `json:"tool_cost"`
	TokenCost      Range `json:"token_cost"`
	CacheCost      Range `json:"cache_cost"`
	TotalCost      Range `json:"total_cost"`
}

// SliceForecast is the predicted next-cycle record for one cube cell.
type SliceForecast struct {
	Key                 SliceKey           `json:"key"`
	FeatureName         string             `json:"feature_name"`
	ModelName           string             `json:"model_name"`
	ContextLabel        string             `json:"context_label"`
	Requests            Range              `json:"requests"`
	UncachedInputTokens Range              `json:"uncached_input_tokens"`
	CacheWriteTokens    Range              `json:"cache_write_tokens"`
	CacheReadTokens     Range              `json:"cache_read_tokens"`
	OutputTokens        Range              `json:"output_tokens"`
	ToolCalls           Range              `json:"tool_calls"`
	ToolCallsByKind     map[string]Range   `json:"tool_calls_by_kind"`
	Cost                CostBreakdown      `json:"cost"`
	TrafficFactor       float64            `json:"traffic_factor"`
	TrafficVersionIDs   []string           `json:"traffic_version_ids,omitempty"`
	CorrectionFactors   map[string]float64 `json:"correction_factors,omitempty"`
	CorrectionNote      string             `json:"correction_note,omitempty"`
	Budget              *BudgetEvaluation  `json:"budget,omitempty"`
}

// Totals aggregates every slice for the whole cycle.
type Totals struct {
	Requests            Range            `json:"requests"`
	UncachedInputTokens Range            `json:"uncached_input_tokens"`
	CacheWriteTokens    Range            `json:"cache_write_tokens"`
	CacheReadTokens     Range            `json:"cache_read_tokens"`
	OutputTokens        Range            `json:"output_tokens"`
	ToolCalls           Range            `json:"tool_calls"`
	ToolCallsByKind     map[string]Range `json:"tool_calls_by_kind"`
	Cost                CostBreakdown    `json:"cost"`
}

// BudgetEntry is one manually maintained budget interval from budgets.json.
// Scope is total | feature | model | slice; Ref is empty for total and the
// feature id / model id / SliceKey otherwise.
type BudgetEntry struct {
	ID    string  `json:"id"`
	Scope string  `json:"scope"`
	Ref   string  `json:"ref,omitempty"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	Cap   float64 `json:"cap,omitempty"`
	Note  string  `json:"note,omitempty"`
}

// BudgetDoc is the manual budget-range configuration file.
type BudgetDoc struct {
	Currency  string        `json:"currency"`
	CycleDays int           `json:"cycle_days"`
	UpdatedAt string        `json:"updated_at,omitempty"`
	Entries   []BudgetEntry `json:"entries"`
}

// BudgetStatus values.
const (
	BudgetWithin  = "within"
	BudgetAtRisk  = "at_risk"
	BudgetOver    = "over"
	BudgetNoEntry = "no_budget"
)

// BudgetEvaluation compares a forecast interval with a budget interval.
type BudgetEvaluation struct {
	EntryID      string  `json:"entry_id"`
	Scope        string  `json:"scope"`
	Ref          string  `json:"ref"`
	BudgetLow    float64 `json:"budget_low"`
	BudgetHigh   float64 `json:"budget_high"`
	ForecastLow  float64 `json:"forecast_low"`
	ForecastBase float64 `json:"forecast_base"`
	ForecastHigh float64 `json:"forecast_high"`
	Utilization  float64 `json:"utilization"`
	Status       string  `json:"status"`
	Message      string  `json:"message"`
}

// TrafficScenario is one mock-provided traffic sensitivity scenario.
type TrafficScenario struct {
	ID              string  `json:"id"`
	Label           string  `json:"label"`
	Kind            string  `json:"kind"` // baseline | percent | shock
	TrafficDeltaPct float64 `json:"traffic_delta_pct"`
	Multiplier      float64 `json:"multiplier"`
	Note            string  `json:"note,omitempty"`
}

// SensitivityRow is the re-computed cost under one traffic scenario.
type SensitivityRow struct {
	Scenario  TrafficScenario `json:"scenario"`
	TokenCost Range           `json:"token_cost"`
	CacheCost Range           `json:"cache_cost"`
	ToolCost  Range           `json:"tool_cost"`
	TotalCost Range           `json:"total_cost"`
	DeltaCost float64         `json:"delta_cost"`
	DeltaPct  float64         `json:"delta_pct"`
}

// TornadoItem is a one-way driver sensitivity around the base forecast.
type TornadoItem struct {
	Driver    string  `json:"driver"`
	ShockPct  float64 `json:"shock_pct"`
	DownDelta float64 `json:"down_delta_cny"`
	UpDelta   float64 `json:"up_delta_cny"`
	DownPct   float64 `json:"down_pct"`
	UpPct     float64 `json:"up_pct"`
	BaseShare float64 `json:"base_share"`
}

// SensitivityDoc groups mock traffic scenarios and computed sensitivity.
type SensitivityDoc struct {
	Source       string            `json:"source"`
	VolatilityCV float64           `json:"traffic_volatility_cv"`
	Scenarios    []TrafficScenario `json:"scenarios"`
	Rows         []SensitivityRow  `json:"rows"`
	Tornado      []TornadoItem     `json:"tornado"`
}

// ReconciliationSummary is the backfill deviation summary embedded in a result.
type ReconciliationSummary struct {
	LastBatchID     string            `json:"last_batch_id,omitempty"`
	LastCycleID     string            `json:"last_cycle_id,omitempty"`
	BackfillCount   int               `json:"backfill_batches"`
	DeviationCount  int               `json:"deviation_records"`
	MaxAbsDeltaPct  float64           `json:"max_abs_delta_pct"`
	CorrectedSlices int               `json:"corrected_slices"`
	AppliedToResult bool              `json:"applied_to_result"`
	TopDeviations   []DeviationRecord `json:"top_deviations"`
}

// Result is the single document the usage page and JSON API are rendered from.
// It is the forecast *result*, never a bill.
type Result struct {
	SchemaVersion  string                 `json:"schema_version"`
	RunID          string                 `json:"run_id"`
	GeneratedAt    string                 `json:"generated_at"`
	CycleID        string                 `json:"cycle_id"`
	PeriodStart    string                 `json:"period_start"`
	PeriodEnd      string                 `json:"period_end"`
	CycleDays      int                    `json:"cycle_days"`
	AsOf           string                 `json:"as_of"`
	Currency       string                 `json:"currency"`
	PriceVersion   string                 `json:"price_version"`
	PriceBook      PriceBook              `json:"price_book"`
	TrafficVersion string                 `json:"traffic_version,omitempty"`
	Catalog        Catalog                `json:"catalog"`
	Slices         []SliceForecast        `json:"slices"`
	Totals         Totals                 `json:"totals"`
	Budget         []BudgetEvaluation     `json:"budget_evaluations"`
	Sensitivity    SensitivityDoc         `json:"sensitivity"`
	Reconciliation *ReconciliationSummary `json:"reconciliation,omitempty"`
	Disclaimer     string                 `json:"disclaimer"`
}

// DeviationRecord stores ONLY the difference between a published forecast
// and backfilled actuals for one slice/metric. The original forecast file is
// never rewritten.
type DeviationRecord struct {
	BatchID          string   `json:"batch_id"`
	CycleID          string   `json:"cycle_id"`
	SliceKey         SliceKey `json:"slice_key"`
	Metric           string   `json:"metric"`
	ForecastBase     float64  `json:"forecast_base"`
	Actual           float64  `json:"actual"`
	Delta            float64  `json:"delta"`
	DeltaPct         float64  `json:"delta_pct"`
	CorrectionFactor float64  `json:"correction_factor"`
}

// BackfillBatch is one imported actuals file and its deviation records.
type BackfillBatch struct {
	BatchID     string            `json:"batch_id"`
	ImportedAt  string            `json:"imported_at"`
	CycleID     string            `json:"cycle_id"`
	SourceFile  string            `json:"source_file"`
	ForecastRef string            `json:"forecast_ref"`
	RecordCount int               `json:"record_count"`
	Records     []DeviationRecord `json:"records"`
}

// DeviationLog is the append-only backfill history.
type DeviationLog struct {
	Batches []BackfillBatch `json:"batches"`
}

// Correction is the deviation-derived multiplicative adjustment for one slice.
// It contains only factors learned from deviations, never a full re-forecast.
type Correction struct {
	Key       string             `json:"key"`
	UpdatedAt string             `json:"updated_at"`
	BatchID   string             `json:"batch_id"`
	Factors   map[string]float64 `json:"factors"`
}

// CorrectionStore holds the latest correction per slice.
type CorrectionStore struct {
	Corrections []Correction `json:"corrections"`
}

// PriceVersionRecord is one retained manual price adjustment version.
type PriceVersionRecord struct {
	Version   string    `json:"version"`
	CreatedAt string    `json:"created_at"`
	Operator  string    `json:"operator"`
	Reason    string    `json:"reason"`
	Source    string    `json:"source"`
	Book      PriceBook `json:"book"`
}

// PriceVersionLog is the append-only price version history.
type PriceVersionLog struct {
	Versions []PriceVersionRecord `json:"versions"`
}

// TrafficAdjustment is one retained manual traffic adjustment. Scope is one
// of all | feature:<id> | model:<id> | slice:<SliceKey>.
type TrafficAdjustment struct {
	VersionID string  `json:"version_id"`
	CreatedAt string  `json:"created_at"`
	Operator  string  `json:"operator"`
	Reason    string  `json:"reason"`
	Scope     string  `json:"scope"`
	Factor    float64 `json:"factor"`
	CycleID   string  `json:"cycle_id,omitempty"`
	Source    string  `json:"source"`
}

// TrafficVersionLog is the append-only traffic adjustment history.
type TrafficVersionLog struct {
	Adjustments []TrafficAdjustment `json:"adjustments"`
}

// Standard metrics forecast by the engine.
const (
	MetricRequests            = "requests"
	MetricUncachedInputTokens = "uncached_input_tokens"
	MetricCacheWriteTokens    = "cache_write_tokens"
	MetricCacheReadTokens     = "cache_read_tokens"
	MetricOutputTokens        = "output_tokens"
)

// ToolMetricKindPrefix prefixes per-kind tool call metrics in deviations.
const ToolMetricKindPrefix = "tool_calls:"

// Disclaimer is shown on the page and every API payload.
const Disclaimer = "本页为基于本地 mock 历史与 Go 标准库模型的预算预测，仅用于规划与敏感度分析，" +
	"不能替代真实账单；实际费用以计费系统出具的账单为准。回填数据仅用于计算偏差并修正偏差部分。"
