package domain

import "time"

// Metric identifies a capacity-relevant time series.
type Metric string

const (
	MetricRequests Metric = "requests"       // 请求数（每时间桶）
	MetricContext  Metric = "context_tokens" // 平均上下文长度（token）
	MetricConcur   Metric = "concurrency"    // 并发峰值
)

// Sample is one historical time bucket of observed telemetry.
type Sample struct {
	Time          time.Time `json:"time"`
	Requests      float64   `json:"requests"`
	ContextTokens float64   `json:"context_tokens"`
	Concurrency   float64   `json:"concurrency"`
}

// Quota is the hard per-model provisioned quota from the provider.
type Quota struct {
	Model            string  `json:"model"`
	RPM              float64 `json:"rpm"`
	TPM              float64 `json:"tpm"`
	MaxConcurrency   float64 `json:"max_concurrency"`
	TokensPerRequest float64 `json:"tokens_per_request"`
}

// LockedCapacity is a human-defined capacity override for [Start, End).
// Locks live in their own JSON file and are never overwritten by forecasts.
type LockedCapacity struct {
	ID          string    `json:"id"`
	Model       string    `json:"model"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	RPM         float64   `json:"rpm"`
	TPM         float64   `json:"tpm"`
	Concurrency float64   `json:"concurrency"`
	Reason      string    `json:"reason"`
	CreatedAt   time.Time `json:"created_at"`
}

// Active reports whether the lock covers time t.
func (l LockedCapacity) Active(t time.Time) bool {
	return !t.Before(l.Start) && t.Before(l.End)
}

// Anomaly is a bucket flagged as an outlier, kept separate from the
// seasonal baseline so spikes do not pollute normal-capacity fitting.
type Anomaly struct {
	Time     time.Time `json:"time"`
	Metric   Metric    `json:"metric"`
	Value    float64   `json:"value"`
	Baseline float64   `json:"baseline"`
	ZScore   float64   `json:"zscore"`
}

// BucketForecast is the forecast for one future bucket of one metric.
type BucketForecast struct {
	Time     time.Time `json:"time"`
	Expected float64   `json:"expected"`
	Lower    float64   `json:"lower"`
	Upper    float64   `json:"upper"`
}

// SeriesForecast bundles a metric forecast with its fitted model details.
type SeriesForecast struct {
	Metric      Metric           `json:"metric"`
	Period      int              `json:"period"`
	Slope       float64          `json:"slope"`
	Intercept   float64          `json:"intercept"`
	Seasonality map[int]float64  `json:"seasonality"`
	ResidualMAD float64          `json:"residual_mad"`
	Buckets     []BucketForecast `json:"buckets"`
}

// ForecastDocument is the full forecast output, persisted to forecasts.json.
type ForecastDocument struct {
	GeneratedAt time.Time        `json:"generated_at"`
	Horizon     int              `json:"horizon"`
	Bucket      time.Duration    `json:"bucket_duration"`
	Series      []SeriesForecast `json:"series"`
	Anomalies   []Anomaly        `json:"anomalies"`
}

// TieredAction describes one degradation tier.
type TieredAction struct {
	Tier        int     `json:"tier"`
	Name        string  `json:"name"`
	TriggerAt   float64 `json:"trigger_utilization"`
	Description string  `json:"description"`
	RecoverRate float64 `json:"recover_rate"` // 该层措施预计回收的负载比例
}

// BucketPlan is the capacity decision for one future bucket.
type BucketPlan struct {
	Time              time.Time `json:"time"`
	Model             string    `json:"model"`
	DemandRPM         float64   `json:"demand_rpm"`
	DemandTPM         float64   `json:"demand_tpm"`
	DemandConcur      float64   `json:"demand_concur"`
	QuotaRPM          float64   `json:"quota_rpm"`
	QuotaTPM          float64   `json:"quota_tpm"`
	QuotaConcur       float64   `json:"quota_concur"`
	RecommendedRPM    float64   `json:"recommended_rpm"`
	RecommendedTPM    float64   `json:"recommended_tpm"`
	RecommendedConcur float64   `json:"recommended_concur"`
	EffectiveRPM      float64   `json:"effective_rpm"`
	EffectiveTPM      float64   `json:"effective_tpm"`
	EffectiveConcur   float64   `json:"effective_concur"`
	LockID            string    `json:"lock_id,omitempty"`
	CapacitySource    string    `json:"capacity_source"` // lock | forecast
	CappedByQuota     bool      `json:"capped_by_quota"`
	MaxUtilization    float64   `json:"max_utilization"`
	DegradationTier   int       `json:"degradation_tier"` // 0 表示无需降级
}

// PlanDocument is the planner output consumed by the HTML page and snapshots.
type PlanDocument struct {
	GeneratedAt time.Time        `json:"generated_at"`
	Model       string           `json:"model"`
	Horizon     int              `json:"horizon"`
	Bucket      time.Duration    `json:"bucket_duration"`
	Anomalies   []Anomaly        `json:"anomalies"`
	Tiers       []TieredAction   `json:"tiers"`
	Buckets     []BucketPlan     `json:"buckets"`
	LockSummary []LockedCapacity `json:"lock_summary"`
}
