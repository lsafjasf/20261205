// Package mock provides the fully local, deterministic data sources for the
// forecast page: the dimension catalogue, 84 days of per-slice telemetry,
// a backfillable billing-actuals document for the completed cycle, and the
// traffic sensitivity scenarios. No network access is involved.
package mock

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"usageforecast/internal/domain"
)

// Fixed demo clock so generated artefacts are reproducible and align with the
// task date (2026-12-05, Asia/Shanghai).
var (
	AsOfDate       = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	NextCycleStart = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	PrevCycleStart = time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	CycleDays      = 30
	HistoryDays    = 84
)

// ModelSpec is the mock-side behaviour multiplier for a model.
type ModelSpec struct {
	ID              string
	DisplayName     string
	TrafficShare    float64
	OutputRatio     float64 // output tokens per average context token
	ToolAffinity    float64 // multiplier on per-request tool calls
	CacheReadShare  float64 // share of context tokens served from cache read
	CacheWriteShare float64 // share written to cache on first use
}

// Catalog returns the fixed feature / context-tier catalogue.
func Catalog() domain.Catalog {
	return domain.Catalog{
		Features: []domain.Feature{
			{ID: "chat", Name: "智能对话", Description: "多轮问答与日常助手会话", TrafficWeight: 0.42},
			{ID: "code_review", Name: "代码评审", Description: "PR 评审与缺陷分析", TrafficWeight: 0.24},
			{ID: "rag", Name: "知识检索问答", Description: "企业知识库检索增强", TrafficWeight: 0.20},
			{ID: "agent", Name: "工具编排 Agent", Description: "多步工具调用与任务编排", TrafficWeight: 0.14},
		},
		ContextTiers: []domain.ContextTier{
			{ID: "ctx_8k", Label: "1K–8K", MinTokens: 1, MaxTokens: 8000, AvgInputTokens: 4200},
			{ID: "ctx_32k", Label: "8K–32K", MinTokens: 8001, MaxTokens: 32000, AvgInputTokens: 18000},
			{ID: "ctx_128k", Label: "32K–128K", MinTokens: 32001, MaxTokens: 128000, AvgInputTokens: 64000},
			{ID: "ctx_256k", Label: "128K–256K", MinTokens: 128001, MaxTokens: 256000, AvgInputTokens: 160000},
		},
	}
}

// Models returns the mock model behaviour specs. The price cards themselves
// live in config/prices.json (manual adjustment file).
func Models() []ModelSpec {
	return []ModelSpec{
		{ID: "gpt-4o", DisplayName: "GPT-4o（mock 价）", TrafficShare: 0.40, OutputRatio: 0.14, ToolAffinity: 1.0, CacheReadShare: 0.42, CacheWriteShare: 0.08},
		{ID: "claude-sonnet-4", DisplayName: "Claude Sonnet 4（mock 价）", TrafficShare: 0.34, OutputRatio: 0.16, ToolAffinity: 1.15, CacheReadShare: 0.55, CacheWriteShare: 0.10},
		{ID: "deepseek-chat", DisplayName: "DeepSeek Chat（mock 价）", TrafficShare: 0.26, OutputRatio: 0.12, ToolAffinity: 0.8, CacheReadShare: 0.35, CacheWriteShare: 0.06},
	}
}

// toolKindMix returns the per-feature share of tool calls by kind.
func toolKindMix(featureID string) map[string]float64 {
	switch featureID {
	case "agent":
		return map[string]float64{"builtin": 0.30, "external": 0.42, "mcp": 0.28}
	case "code_review":
		return map[string]float64{"builtin": 0.55, "external": 0.30, "mcp": 0.15}
	case "rag":
		return map[string]float64{"builtin": 0.62, "external": 0.28, "mcp": 0.10}
	default: // chat
		return map[string]float64{"builtin": 0.70, "external": 0.22, "mcp": 0.08}
	}
}

// toolCallsPerRequest returns expected tool calls per request for a feature.
func toolCallsPerRequest(featureID string) float64 {
	switch featureID {
	case "agent":
		return 7.5
	case "code_review":
		return 2.6
	case "rag":
		return 1.4
	default:
		return 0.55
	}
}

// weekdayFactor gives deterministic weekly seasonality per feature. Weekday is
// time.Weekday (0=Sunday).
func weekdayFactor(featureID string, wd time.Weekday) float64 {
	weekend := wd == time.Saturday || wd == time.Sunday
	switch featureID {
	case "code_review":
		if weekend {
			return 0.42
		}
		return 1.12
	case "agent":
		if weekend {
			return 0.62
		}
		return 1.08
	case "rag":
		if weekend {
			return 0.78
		}
		return 1.05
	default:
		if weekend {
			return 0.72
		}
		return 1.06
	}
}

// tierShare distributes traffic across context tiers per feature. Long-context
// work (code review / agent) leans on the larger buckets.
func tierShare(featureID, tierID string) float64 {
	shares := map[string]map[string]float64{
		"chat":        {"ctx_8k": 0.52, "ctx_32k": 0.30, "ctx_128k": 0.14, "ctx_256k": 0.04},
		"code_review": {"ctx_8k": 0.18, "ctx_32k": 0.34, "ctx_128k": 0.34, "ctx_256k": 0.14},
		"rag":         {"ctx_8k": 0.30, "ctx_32k": 0.38, "ctx_128k": 0.24, "ctx_256k": 0.08},
		"agent":       {"ctx_8k": 0.16, "ctx_32k": 0.30, "ctx_128k": 0.36, "ctx_256k": 0.18},
	}
	if m, ok := shares[featureID]; ok {
		return m[tierID]
	}
	return 0.25
}

// dailyRequestBase is the total platform request volume per day at day 0,
// calibrated to a mid-size product team so a 30-day cycle lands in a
// readable tens-of-thousands CNY budget range.
const dailyRequestBase = 720.0

// growthPerDay is the baked-in organic traffic growth trend.
const growthPerDay = 0.0032

// sliceDay generates one day of usage for one cube slice. The returned values
// are deterministic given the seeded rng.
func sliceDay(rng *rand.Rand, f domain.Feature, m ModelSpec, tier domain.ContextTier, dayIndex int, date time.Time) domain.SliceUsage {
	noise := 1 + rng.NormFloat64()*0.07
	growth := 1 + growthPerDay*float64(dayIndex)
	requests := dailyRequestBase * f.TrafficWeight * m.TrafficShare * tierShare(f.ID, tier.ID) *
		growth * weekdayFactor(f.ID, date.Weekday()) * noise
	if requests < 0 {
		requests = 0
	}

	ctx := tier.AvgInputTokens
	totalInput := requests * ctx
	cacheRead := totalInput * m.CacheReadShare * (1 + rng.NormFloat64()*0.05)
	cacheWrite := totalInput * m.CacheWriteShare * (1 + rng.NormFloat64()*0.05)
	uncached := totalInput - cacheRead - cacheWrite
	if uncached < 0 {
		uncached = 0
	}
	output := requests * ctx * m.OutputRatio * (1 + rng.NormFloat64()*0.06)

	toolTotal := requests * toolCallsPerRequest(f.ID) * m.ToolAffinity * (1 + rng.NormFloat64()*0.08)
	kinds := toolKindMix(f.ID)
	toolCalls := make(map[string]float64, len(kinds))
	kindNames := make([]string, 0, len(kinds))
	for kind := range kinds {
		kindNames = append(kindNames, kind)
	}
	sort.Strings(kindNames)
	for _, kind := range kindNames {
		share := kinds[kind]
		toolCalls[kind] = math.Max(0, toolTotal*share*(1+rng.NormFloat64()*0.04))
	}

	return domain.SliceUsage{
		Key:                 domain.SliceKey{FeatureID: f.ID, ModelID: m.ID, ContextTier: tier.ID},
		Requests:            requests,
		UncachedInputTokens: uncached,
		CacheWriteTokens:    cacheWrite,
		CacheReadTokens:     cacheRead,
		OutputTokens:        output,
		ToolCalls:           toolCalls,
	}
}

// GenerateHistory builds HistoryDays contiguous daily samples ending at AsOf.
func GenerateHistory(seed int) domain.History {
	rng := rand.New(rand.NewSource(int64(seed)))
	catalog := Catalog()
	models := Models()
	start := AsOfDate.AddDate(0, 0, -(HistoryDays - 1))

	samples := make([]domain.DaySample, 0, HistoryDays)
	for d := 0; d < HistoryDays; d++ {
		date := start.AddDate(0, 0, d)
		day := domain.DaySample{Date: date.Format("2006-01-02")}
		for _, f := range catalog.Features {
			for _, m := range models {
				for _, tier := range catalog.ContextTiers {
					day.Slices = append(day.Slices, sliceDay(rng, f, m, tier, d, date))
				}
			}
		}
		samples = append(samples, day)
	}
	return domain.History{
		Seed: seed, AsOf: AsOfDate.Format("2006-01-02"), Days: HistoryDays,
		Catalog: catalog, Samples: samples,
	}
}

// GenerateActuals simulates the real billing export for the completed cycle
// (PrevCycleStart + CycleDays). It re-simulates the same demand model over
// that window with an independent seed and adds a few deliberate, slice-scoped
// realization biases so backfill produces meaningful deviations.
func GenerateActuals(seed int) domain.ActualsDoc {
	rng := rand.New(rand.NewSource(int64(seed) + 7919))
	catalog := Catalog()
	models := Models()
	acc := make(map[string]*domain.ActualRecord)
	order := make([]domain.SliceKey, 0, len(catalog.Features)*len(models)*len(catalog.ContextTiers))

	// Deliberate real-world drift vs the telemetry trend the forecaster saw:
	// agent launch lifted agent traffic; code review grew longer contexts.
	bias := map[string]float64{
		"agent":       1.09,
		"code_review": 1.045,
		"rag":         0.985,
		"chat":        1.012,
	}
	dayIndexBase := HistoryDays - CycleDays // cycle starts at sample day 54
	for d := 0; d < CycleDays; d++ {
		date := PrevCycleStart.AddDate(0, 0, d)
		for _, f := range catalog.Features {
			for _, m := range models {
				for _, tier := range catalog.ContextTiers {
					u := sliceDay(rng, f, m, tier, dayIndexBase+d, date)
					mult := bias[f.ID]
					if f.ID == "code_review" && tier.ID == "ctx_128k" {
						mult *= 1.08 // longer-context mix drifted up
					}
					u.Requests *= mult
					u.UncachedInputTokens *= mult
					u.CacheWriteTokens *= mult
					u.CacheReadTokens *= mult
					u.OutputTokens *= mult
					for k := range u.ToolCalls {
						u.ToolCalls[k] *= mult
					}
					key := u.Key.Key()
					rec, ok := acc[key]
					if !ok {
						rec = &domain.ActualRecord{Key: u.Key, ToolCalls: map[string]float64{}}
						acc[key] = rec
						order = append(order, u.Key)
					}
					rec.Requests += u.Requests
					rec.UncachedInputTokens += u.UncachedInputTokens
					rec.CacheWriteTokens += u.CacheWriteTokens
					rec.CacheReadTokens += u.CacheReadTokens
					rec.OutputTokens += u.OutputTokens
					for k, v := range u.ToolCalls {
						rec.ToolCalls[k] += v
					}
				}
			}
		}
	}
	records := make([]domain.ActualRecord, 0, len(order))
	for _, k := range order {
		records = append(records, *acc[k.Key()])
	}
	return domain.ActualsDoc{
		CycleID:     "2026-11",
		PeriodStart: PrevCycleStart.Format("2006-01-02"),
		PeriodEnd:   PrevCycleStart.AddDate(0, 0, CycleDays-1).Format("2006-01-02"),
		Source:      "local-mock-billing-export",
		ImportedAt:  time.Now().UTC().Format(time.RFC3339),
		Records:     records,
	}
}

// TrafficScenarios returns the mock-provided traffic sensitivity scenarios.
// The shock bands are derived from the observed day-to-day volatility of the
// generated history so the sensitivity table is grounded in local mock data.
func TrafficScenarios(h domain.History, seed int) ([]domain.TrafficScenario, float64) {
	cv := TrafficVolatilityCV(h)
	shock := math.Min(0.18, math.Max(0.12, cv*6.0))
	scenarios := []domain.TrafficScenario{
		{ID: "baseline", Label: "基准流量", Kind: "baseline", TrafficDeltaPct: 0, Multiplier: 1, Note: "预测中心情景"},
		{ID: "down_20", Label: "流量 -20%", Kind: "percent", TrafficDeltaPct: -20, Multiplier: 0.8, Note: "淡季/活动结束"},
		{ID: "down_10", Label: "流量 -10%", Kind: "percent", TrafficDeltaPct: -10, Multiplier: 0.9},
		{ID: "up_10", Label: "流量 +10%", Kind: "percent", TrafficDeltaPct: 10, Multiplier: 1.1},
		{ID: "up_20", Label: "流量 +20%", Kind: "percent", TrafficDeltaPct: 20, Multiplier: 1.2, Note: "常规增长上沿"},
		{ID: "mock_shock_up", Label: fmt.Sprintf("Mock 波动冲击 +%.0f%%", shock*100), Kind: "shock", TrafficDeltaPct: shock * 100, Multiplier: 1 + shock, Note: "由本地 mock 历史日波动推导"},
		{ID: "mock_shock_down", Label: fmt.Sprintf("Mock 波动冲击 -%.0f%%", shock*100), Kind: "shock", TrafficDeltaPct: -shock * 100, Multiplier: 1 - shock, Note: "由本地 mock 历史日波动推导"},
	}
	return scenarios, cv
}

// TrafficVolatilityCV computes the residual coefficient of variation of
// platform daily request volume after removing both the linear growth trend
// and the weekly seasonality, so the mock-derived sensitivity shock reflects
// unpredictable day-to-day volatility rather than the weekday calendar.
func TrafficVolatilityCV(h domain.History) float64 {
	n := len(h.Samples)
	if n < 3 {
		return 0.1
	}
	totals := make([]float64, n)
	dates := make([]time.Time, n)
	for i, day := range h.Samples {
		for _, s := range day.Slices {
			totals[i] += s.Requests
		}
		if t, err := time.Parse("2006-01-02", day.Date); err == nil {
			dates[i] = t
		} else {
			dates[i] = AsOfDate.AddDate(0, 0, -(HistoryDays-1)+i)
		}
	}

	// Weekly seasonal multipliers centred at 1.
	var wSum [7]float64
	var wCount [7]int
	var grand float64
	for i := range totals {
		wd := int(dates[i].Weekday())
		wSum[wd] += totals[i]
		wCount[wd]++
		grand += totals[i]
	}
	grandMean := grand / float64(n)
	var wf [7]float64
	wfSum := 0.0
	for w := 0; w < 7; w++ {
		if wCount[w] > 0 && grandMean > 0 {
			wf[w] = (wSum[w] / float64(wCount[w])) / grandMean
		} else {
			wf[w] = 1
		}
		wfSum += wf[w]
	}
	for w := range wf {
		wf[w] /= wfSum / 7
	}

	adj := make([]float64, n)
	xs := make([]float64, n)
	for i := range totals {
		xs[i] = float64(i)
		f := wf[int(dates[i].Weekday())]
		if f <= 0 {
			f = 1
		}
		adj[i] = totals[i] / f
	}
	slope, intercept := linearFit(xs, adj)

	var sumSq float64
	for i := range totals {
		fittedRaw := (intercept + slope*float64(i)) * wf[int(dates[i].Weekday())]
		res := totals[i] - fittedRaw
		sumSq += res * res
	}
	sigma := math.Sqrt(sumSq / float64(n))
	if grandMean == 0 {
		return 0.1
	}
	cv := sigma / grandMean
	if cv < 0.02 {
		return 0.02
	}
	return cv
}

// linearFit returns slope and intercept of the least-squares line y=a+b*x.
func linearFit(x, y []float64) (slope, intercept float64) {
	n := float64(len(x))
	var sx, sy, sxx, sxy float64
	for i := range x {
		sx += x[i]
		sy += y[i]
		sxx += x[i] * x[i]
		sxy += x[i] * y[i]
	}
	den := n*sxx - sx*sx
	if den == 0 {
		return 0, sy / n
	}
	slope = (n*sxy - sx*sy) / den
	intercept = (sy - slope*sx) / n
	return slope, intercept
}
