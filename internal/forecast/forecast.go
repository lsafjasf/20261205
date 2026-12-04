// Package forecast builds the next-cycle prediction cube (feature x model x
// context tier) from local mock history. It combines a weekly-seasonal linear
// trend model, versioned manual traffic factors, deviation-only backfill
// corrections, versioned price books, manual budget ranges and mock-provided
// traffic sensitivity scenarios. Standard library only.
package forecast

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/pricing"
)

// SchemaVersion is bumped when the result document shape changes.
const SchemaVersion = "1.0"

// TrafficResolution is the resolved manual traffic adjustment for one slice.
type TrafficResolution struct {
	Factor     float64
	VersionIDs []string
}

// BuildInput carries everything Build needs.
type BuildInput struct {
	RunID          string
	Now            time.Time
	History        domain.History
	CycleID        string
	CycleStart     time.Time
	CycleDays      int
	Book           domain.PriceBook
	Budgets        domain.BudgetDoc
	Corrections    []domain.Correction
	Traffic        map[string]TrafficResolution
	Scenarios      []domain.TrafficScenario
	VolatilityCV   float64
	TrafficShock   float64 // mock-derived shock fraction for the tornado driver
	Reconciliation *domain.ReconciliationSummary
	TrafficVersion string
}

// Build produces the full result document.
func Build(in BuildInput) (*domain.Result, error) {
	if len(in.History.Samples) == 0 {
		return nil, fmt.Errorf("forecast: empty history")
	}
	if err := pricing.Validate(in.Book); err != nil {
		return nil, err
	}
	days := in.CycleDays
	if days <= 0 {
		days = 30
	}

	dateIndex := make(map[string]time.Time, len(in.History.Samples))
	for _, d := range in.History.Samples {
		t, err := time.Parse("2006-01-02", d.Date)
		if err != nil {
			return nil, fmt.Errorf("forecast: bad sample date %q: %w", d.Date, err)
		}
		dateIndex[d.Date] = t
	}
	orderedDates := make([]time.Time, 0, len(in.History.Samples))
	for _, d := range in.History.Samples {
		orderedDates = append(orderedDates, dateIndex[d.Date])
	}

	featureName := map[string]string{}
	for _, f := range in.History.Catalog.Features {
		featureName[f.ID] = f.Name
	}
	contextLabel := map[string]string{}
	for _, t := range in.History.Catalog.ContextTiers {
		contextLabel[t.ID] = t.Label
	}

	// Enumerate the cube from the first day (mock emits every slice daily).
	keys := make([]domain.SliceKey, 0, len(in.History.Samples[0].Slices))
	for _, su := range in.History.Samples[0].Slices {
		keys = append(keys, su.Key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].Key() < keys[j].Key() })

	correctionByKey := map[string]domain.Correction{}
	for _, c := range in.Corrections {
		correctionByKey[c.Key] = c
	}

	slices := make([]domain.SliceForecast, 0, len(keys))
	for _, key := range keys {
		sf, err := buildSlice(in, key, orderedDates, featureName, contextLabel, correctionByKey)
		if err != nil {
			return nil, err
		}
		slices = append(slices, sf)
	}

	totals := buildTotals(slices)
	budgetEvals := evaluateBudgets(in.Budgets, slices, totals.Cost.TotalCost)
	attachSliceBudgets(slices, budgetEvals)

	sensitivity := buildSensitivity(in, totals.Cost)

	periodEnd := in.CycleStart.AddDate(0, 0, days-1)
	res := &domain.Result{
		SchemaVersion:  SchemaVersion,
		RunID:          in.RunID,
		GeneratedAt:    in.Now.UTC().Format(time.RFC3339),
		CycleID:        in.CycleID,
		PeriodStart:    in.CycleStart.Format("2006-01-02"),
		PeriodEnd:      periodEnd.Format("2006-01-02"),
		CycleDays:      days,
		AsOf:           in.History.AsOf,
		Currency:       domain.Currency,
		PriceVersion:   in.Book.Version,
		PriceBook:      in.Book,
		TrafficVersion: in.TrafficVersion,
		Catalog:        in.History.Catalog,
		Slices:         slices,
		Totals:         totals,
		Budget:         budgetEvals,
		Sensitivity:    sensitivity,
		Reconciliation: in.Reconciliation,
		Disclaimer:     domain.Disclaimer,
	}
	return res, nil
}

func buildSlice(
	in BuildInput,
	key domain.SliceKey,
	orderedDates []time.Time,
	featureName, contextLabel map[string]string,
	correctionByKey map[string]domain.Correction,
) (domain.SliceForecast, error) {
	n := len(in.History.Samples)
	reqV := make([]float64, n)
	uncachedV := make([]float64, n)
	cwV := make([]float64, n)
	crV := make([]float64, n)
	outV := make([]float64, n)
	toolTotalV := make([]float64, n)
	kindSet := map[string]bool{}

	for i, day := range in.History.Samples {
		var u *domain.SliceUsage
		for j := range day.Slices {
			if day.Slices[j].Key.Key() == key.Key() {
				u = &day.Slices[j]
				break
			}
		}
		if u == nil {
			continue
		}
		reqV[i] = u.Requests
		uncachedV[i] = u.UncachedInputTokens
		cwV[i] = u.CacheWriteTokens
		crV[i] = u.CacheReadTokens
		outV[i] = u.OutputTokens
		for kind, v := range u.ToolCalls {
			kindSet[kind] = true
			toolTotalV[i] += v
		}
	}
	// Build aligned per-kind series (days without the kind stay zero).
	kinds := make([]string, 0, len(kindSet))
	for k := range kindSet {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	kindSeries := make(map[string][]float64, len(kinds))
	for _, k := range kinds {
		series := make([]float64, n)
		for i, day := range in.History.Samples {
			for j := range day.Slices {
				if day.Slices[j].Key.Key() == key.Key() {
					series[i] = day.Slices[j].ToolCalls[k]
					break
				}
			}
		}
		kindSeries[k] = series
	}
	sf := domain.SliceForecast{
		Key:             key,
		FeatureName:     featureName[key.FeatureID],
		ModelName:       key.ModelID,
		ContextLabel:    contextLabel[key.ContextTier],
		ToolCallsByKind: map[string]domain.Range{},
	}
	if mp, ok := in.Book.ModelPrice(key.ModelID); ok {
		sf.ModelName = mp.DisplayName
	}

	sf.Requests = forecastSeries(orderedDates, reqV, in.CycleStart, in.CycleDays)
	sf.UncachedInputTokens = forecastSeries(orderedDates, uncachedV, in.CycleStart, in.CycleDays)
	sf.CacheWriteTokens = forecastSeries(orderedDates, cwV, in.CycleStart, in.CycleDays)
	sf.CacheReadTokens = forecastSeries(orderedDates, crV, in.CycleStart, in.CycleDays)
	sf.OutputTokens = forecastSeries(orderedDates, outV, in.CycleStart, in.CycleDays)
	sf.ToolCalls = forecastSeries(orderedDates, toolTotalV, in.CycleStart, in.CycleDays)
	for _, k := range kinds {
		sf.ToolCallsByKind[k] = forecastSeries(orderedDates, kindSeries[k], in.CycleStart, in.CycleDays)
	}

	// Versioned manual traffic adjustment (resolved across scopes).
	res := in.Traffic[key.Key()]
	if res.Factor > 0 && res.Factor != 1 {
		for _, r := range []*domain.Range{
			&sf.Requests, &sf.UncachedInputTokens, &sf.CacheWriteTokens,
			&sf.CacheReadTokens, &sf.OutputTokens, &sf.ToolCalls,
		} {
			*r = scaleRange(*r, res.Factor)
		}
		for k, r := range sf.ToolCallsByKind {
			sf.ToolCallsByKind[k] = scaleRange(r, res.Factor)
		}
		sf.TrafficFactor = res.Factor
		sf.TrafficVersionIDs = append([]string(nil), res.VersionIDs...)
	} else {
		sf.TrafficFactor = 1
	}

	// Deviation-only backfill corrections: scale exactly the metrics the
	// backfill produced factors for. The original forecast is not mutated.
	if corr, ok := correctionByKey[key.Key()]; ok && len(corr.Factors) > 0 {
		sf.CorrectionFactors = map[string]float64{}
		applyCorrection := func(metric string, r *domain.Range) {
			if f, ok := corr.Factors[metric]; ok && f > 0 {
				*r = scaleRange(*r, f)
				sf.CorrectionFactors[metric] = f
			}
		}
		applyCorrection(domain.MetricRequests, &sf.Requests)
		applyCorrection(domain.MetricUncachedInputTokens, &sf.UncachedInputTokens)
		applyCorrection(domain.MetricCacheWriteTokens, &sf.CacheWriteTokens)
		applyCorrection(domain.MetricCacheReadTokens, &sf.CacheReadTokens)
		applyCorrection(domain.MetricOutputTokens, &sf.OutputTokens)
		if f, ok := corr.Factors["tool_calls"]; ok && f > 0 {
			sf.ToolCalls = scaleRange(sf.ToolCalls, f)
			sf.CorrectionFactors["tool_calls"] = f
			for k, r := range sf.ToolCallsByKind {
				sf.ToolCallsByKind[k] = scaleRange(r, f)
			}
		}
		for k, r := range sf.ToolCallsByKind {
			if f, ok := corr.Factors[domain.ToolMetricKindPrefix+k]; ok && f > 0 {
				sf.ToolCallsByKind[k] = scaleRange(r, f)
				sf.CorrectionFactors[domain.ToolMetricKindPrefix+k] = f
			}
		}
		if len(sf.CorrectionFactors) > 0 {
			sf.CorrectionNote = "已应用回填偏差修正（仅偏差因子）"
		}
	}

	q := pricing.QuantitySet{
		UncachedInput: sf.UncachedInputTokens,
		CacheWrite:    sf.CacheWriteTokens,
		CacheRead:     sf.CacheReadTokens,
		Output:        sf.OutputTokens,
		ToolByKind:    sf.ToolCallsByKind,
	}
	cost, err := pricing.SliceCost(in.Book, key.ModelID, q)
	if err != nil {
		return domain.SliceForecast{}, err
	}
	sf.Cost = cost
	return sf, nil
}

func buildTotals(slices []domain.SliceForecast) domain.Totals {
	t := domain.Totals{ToolCallsByKind: map[string]domain.Range{}}
	for _, s := range slices {
		addRange(&t.Requests, s.Requests)
		addRange(&t.UncachedInputTokens, s.UncachedInputTokens)
		addRange(&t.CacheWriteTokens, s.CacheWriteTokens)
		addRange(&t.CacheReadTokens, s.CacheReadTokens)
		addRange(&t.OutputTokens, s.OutputTokens)
		addRange(&t.ToolCalls, s.ToolCalls)
		for k, r := range s.ToolCallsByKind {
			acc := t.ToolCallsByKind[k]
			addRange(&acc, r)
			t.ToolCallsByKind[k] = acc
		}
	}
	t.Cost = pricing.SumCosts(slices)
	return t
}

// Evaluate compares a forecast interval against a manual budget entry.
func Evaluate(entry domain.BudgetEntry, fc domain.Range) domain.BudgetEvaluation {
	eval := domain.BudgetEvaluation{
		EntryID:      entry.ID,
		Scope:        entry.Scope,
		Ref:          entry.Ref,
		BudgetLow:    entry.Low,
		BudgetHigh:   entry.High,
		ForecastLow:  fc.Low,
		ForecastBase: fc.Base,
		ForecastHigh: fc.High,
	}
	if entry.High > 0 {
		eval.Utilization = fc.Base / entry.High
	}
	switch {
	case fc.Base > entry.High:
		eval.Status = domain.BudgetOver
		eval.Message = fmt.Sprintf("中心预测 ¥%.2f 已超出预算上限 ¥%.2f（利用率 %.0f%%）", fc.Base, entry.High, eval.Utilization*100)
	case fc.High > entry.High:
		eval.Status = domain.BudgetAtRisk
		eval.Message = fmt.Sprintf("区间上沿 ¥%.2f 超过预算上限 ¥%.2f，中心值 ¥%.2f 尚在区间内", fc.High, entry.High, fc.Base)
	default:
		eval.Status = domain.BudgetWithin
		eval.Message = fmt.Sprintf("预测区间 ¥%.2f–¥%.2f 位于预算区间 ¥%.2f–¥%.2f 内", fc.Low, fc.High, entry.Low, entry.High)
	}
	return eval
}

func rangeForEntry(entry domain.BudgetEntry, slices []domain.SliceForecast, total domain.Range) domain.Range {
	switch entry.Scope {
	case "total":
		return total
	case "feature":
		var acc domain.Range
		for _, s := range slices {
			if s.Key.FeatureID == entry.Ref {
				addRange(&acc, s.Cost.TotalCost)
			}
		}
		return acc
	case "model":
		var acc domain.Range
		for _, s := range slices {
			if s.Key.ModelID == entry.Ref {
				addRange(&acc, s.Cost.TotalCost)
			}
		}
		return acc
	case "slice":
		for _, s := range slices {
			if s.Key.Key() == entry.Ref {
				return s.Cost.TotalCost
			}
		}
	}
	return domain.Range{}
}

func evaluateBudgets(doc domain.BudgetDoc, slices []domain.SliceForecast, total domain.Range) []domain.BudgetEvaluation {
	evals := make([]domain.BudgetEvaluation, 0, len(doc.Entries))
	for _, e := range doc.Entries {
		evals = append(evals, Evaluate(e, rangeForEntry(e, slices, total)))
	}
	return evals
}

func attachSliceBudgets(slices []domain.SliceForecast, evals []domain.BudgetEvaluation) {
	byRef := map[string]*domain.BudgetEvaluation{}
	for i := range evals {
		if evals[i].Scope == "slice" {
			byRef[evals[i].Ref] = &evals[i]
		}
	}
	for i := range slices {
		if ev, ok := byRef[slices[i].Key.Key()]; ok {
			slices[i].Budget = ev
		}
	}
}

func buildSensitivity(in BuildInput, cost domain.CostBreakdown) domain.SensitivityDoc {
	scenarios := in.Scenarios
	if len(scenarios) == 0 {
		scenarios = []domain.TrafficScenario{
			{ID: "baseline", Label: "基准流量", Kind: "baseline", Multiplier: 1},
			{ID: "down_10", Label: "流量 -10%", Kind: "percent", TrafficDeltaPct: -10, Multiplier: 0.9},
			{ID: "up_10", Label: "流量 +10%", Kind: "percent", TrafficDeltaPct: 10, Multiplier: 1.1},
			{ID: "up_20", Label: "流量 +20%", Kind: "percent", TrafficDeltaPct: 20, Multiplier: 1.2},
		}
	}
	rows := make([]domain.SensitivityRow, 0, len(scenarios))
	baseTotal := cost.TotalCost.Base
	for _, sc := range scenarios {
		m := sc.Multiplier
		row := domain.SensitivityRow{
			Scenario:  sc,
			TokenCost: scaleRange(cost.TokenCost, m),
			CacheCost: scaleRange(cost.CacheCost, m),
			ToolCost:  scaleRange(cost.ToolCost, m),
			TotalCost: scaleRange(cost.TotalCost, m),
			DeltaCost: round2(baseTotal * (m - 1)),
		}
		if baseTotal != 0 {
			row.DeltaPct = (m - 1) * 100
		}
		rows = append(rows, row)
	}

	shock := in.TrafficShock
	if shock <= 0 {
		shock = 0.1
	}
	tornado := []domain.TornadoItem{
		tornadoDriver("流量总量（mock 场景）", shock, baseTotal, baseTotal),
		tornadoDriver("输入 Token 单价", 0.10, cost.InputCost.Base, baseTotal),
		tornadoDriver("输出 Token 单价", 0.10, cost.OutputCost.Base, baseTotal),
		tornadoDriver("缓存读单价", 0.20, cost.CacheReadCost.Base, baseTotal),
		tornadoDriver("缓存写单价", 0.15, cost.CacheWriteCost.Base, baseTotal),
		tornadoDriver("工具调用单价", 0.20, cost.ToolCost.Base, baseTotal),
	}
	sort.SliceStable(tornado, func(i, j int) bool {
		return mathAbs(tornado[i].UpDelta) > mathAbs(tornado[j].UpDelta)
	})
	return domain.SensitivityDoc{
		Source:       "local-mock",
		VolatilityCV: in.VolatilityCV,
		Scenarios:    scenarios,
		Rows:         rows,
		Tornado:      tornado,
	}
}

func tornadoDriver(driver string, shockFrac, driverBase, totalBase float64) domain.TornadoItem {
	up := driverBase * shockFrac
	down := -up
	item := domain.TornadoItem{
		Driver:    driver,
		ShockPct:  shockFrac * 100,
		DownDelta: round2(down),
		UpDelta:   round2(up),
	}
	if totalBase != 0 {
		item.DownPct = down / totalBase * 100
		item.UpPct = up / totalBase * 100
		item.BaseShare = driverBase / totalBase
	}
	return item
}

func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// ResolveTraffic maps every cube slice to its resolved manual traffic factor
// by combining matching versioned adjustments. Same-scope adjustments follow
// latest-wins; distinct scopes (all / feature / model / slice) compose.
func ResolveTraffic(log domain.TrafficVersionLog, keys []domain.SliceKey) map[string]TrafficResolution {
	out := make(map[string]TrafficResolution, len(keys))
	for _, key := range keys {
		type chosen struct {
			adj domain.TrafficAdjustment
		}
		byScope := map[string]domain.TrafficAdjustment{}
		for _, adj := range log.Adjustments {
			if adj.Source == "baseline" || adj.VersionID == "tv-baseline" {
				continue
			}
			if !scopeMatches(adj.Scope, key) {
				continue
			}
			byScope[scopeLevel(adj.Scope)] = adj // later record wins at same scope
		}
		factor := 1.0
		var ids []string
		// Apply broad scopes first for stable provenance order.
		for _, level := range []string{"all", "feature", "model", "slice"} {
			if adj, ok := byScope[level]; ok {
				factor *= adj.Factor
				ids = append(ids, adj.VersionID)
			}
		}
		out[key.Key()] = TrafficResolution{Factor: factor, VersionIDs: ids}
	}
	return out
}

func scopeLevel(scope string) string {
	if scope == "all" {
		return "all"
	}
	if strings.HasPrefix(scope, "feature:") {
		return "feature"
	}
	if strings.HasPrefix(scope, "model:") {
		return "model"
	}
	if strings.HasPrefix(scope, "slice:") {
		return "slice"
	}
	return scope
}

func scopeMatches(scope string, key domain.SliceKey) bool {
	if scope == "all" {
		return true
	}
	if v, ok := strings.CutPrefix(scope, "feature:"); ok {
		return v == key.FeatureID
	}
	if v, ok := strings.CutPrefix(scope, "model:"); ok {
		return v == key.ModelID
	}
	if v, ok := strings.CutPrefix(scope, "slice:"); ok {
		return v == key.Key()
	}
	return false
}

// LatestTrafficVersion returns the newest non-baseline adjustment id.
func LatestTrafficVersion(log domain.TrafficVersionLog) string {
	latest := ""
	for _, adj := range log.Adjustments {
		if adj.Source == "baseline" {
			continue
		}
		if adj.VersionID > latest { // ids are timestamp-prefixed, lexicographic works
			latest = adj.VersionID
		}
	}
	return latest
}
