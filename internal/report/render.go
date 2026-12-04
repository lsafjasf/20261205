// Package report renders the AI usage forecast page from a Result document
// using an embedded HTML template and inline SVG charts. The page is always
// derived from the persisted forecast result; it contains no hard-coded
// numbers.
package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"sort"
	"strconv"
	"strings"

	"usageforecast/internal/domain"
)

//go:embed template.html
var templateSource string

var pageTemplate = template.Must(template.New("page").Parse(templateSource))

// KPI is one top-level metric card.
type KPI struct {
	Label string
	Value string
	Sub   string
	Class string
}

// BudgetRow is the budget-vs-forecast comparison table row.
type BudgetRow struct {
	ID          string
	ScopeLabel  string
	Ref         string
	Budget      string
	Forecast    string
	Utilization string
	Status      string
	Class       string
	Message     string
}

// DimRow is a dimension summary (feature / model / context tier).
type DimRow struct {
	Name   string
	Detail string
	Low    string
	Base   string
	High   string
	Share  string
	Status string
	Class  string
}

// SliceRow is one cube row in the detail table.
type SliceRow struct {
	Key          string
	FeatureID    string
	FeatureName  string
	ModelName    string
	ContextLabel string
	InputTokens  string
	CacheTokens  string
	OutputTokens string
	ToolCalls    string
	TokenCost    string
	CacheCost    string
	ToolCost     string
	TotalBase    string
	TotalRange   string
	Status       string
	StatusClass  string
	BudgetText   string
	Correction   string
	TrafficTag   string
}

// SensRow is a traffic sensitivity table row.
type SensRow struct {
	Label     string
	Kind      string
	DeltaPct  string
	DeltaCost string
	Total     string
	Range     string
	Class     string
}

// TornadoRow is a one-way driver sensitivity row.
type TornadoRow struct {
	Driver  string
	Shock   string
	Down    string
	Up      string
	DownPct string
	UpPct   string
	Share   string
	BarDown template.HTML
	BarUp   template.HTML
}

// DeviationRow is one top backfill deviation.
type DeviationRow struct {
	Cycle    string
	Slice    string
	Metric   string
	Forecast string
	Actual   string
	DeltaPct string
	Factor   string
	Class    string
}

// VersionRow is a price or traffic version history row.
type VersionRow struct {
	ID       string
	At       string
	Operator string
	Reason   string
	Detail   string
	Current  bool
}

// PageView is the fully formatted template model.
type PageView struct {
	Title           string
	GeneratedAt     string
	CycleID         string
	Period          string
	CycleDays       int
	RunID           string
	PriceVersion    string
	TrafficVersion  string
	Currency        string
	Disclaimer      string
	KPIs            []KPI
	BudgetBanner    *BudgetRow
	BudgetRows      []BudgetRow
	FeatureChart    template.HTML
	SensChart       template.HTML
	FeatureRows     []DimRow
	ModelRows       []DimRow
	ContextRows     []DimRow
	SliceRows       []SliceRow
	SensRows        []SensRow
	TornadoRows     []TornadoRow
	DeviationRows   []DeviationRow
	ReconSummary    []KPI
	PriceVersions   []VersionRow
	TrafficVersions []VersionRow
	HasRecon        bool
	HasVersions     bool
}

// Render writes the rendered page for res and version logs to w.
func Render(w io.Writer, res *domain.Result, priceLog domain.PriceVersionLog, trafficLog domain.TrafficVersionLog) error {
	view := BuildView(res, priceLog, trafficLog)
	return pageTemplate.Execute(w, view)
}

// RenderBytes returns the rendered HTML bytes.
func RenderBytes(res *domain.Result, priceLog domain.PriceVersionLog, trafficLog domain.TrafficVersionLog) ([]byte, error) {
	var buf bytes.Buffer
	if err := Render(&buf, res, priceLog, trafficLog); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func statusClass(status string) string {
	switch status {
	case domain.BudgetOver:
		return "st-over"
	case domain.BudgetAtRisk:
		return "st-risk"
	case domain.BudgetWithin:
		return "st-ok"
	default:
		return "st-none"
	}
}

func statusLabel(status string) string {
	switch status {
	case domain.BudgetOver:
		return "超预算"
	case domain.BudgetAtRisk:
		return "有风险"
	case domain.BudgetWithin:
		return "预算内"
	default:
		return "无预算"
	}
}

// BuildView converts the result document into formatted view rows.
func BuildView(res *domain.Result, priceLog domain.PriceVersionLog, trafficLog domain.TrafficVersionLog) PageView {
	v := PageView{
		Title:          "AI 用量预测 · 下一周期预算与敏感度",
		GeneratedAt:    res.GeneratedAt,
		CycleID:        res.CycleID,
		Period:         res.PeriodStart + " 至 " + res.PeriodEnd,
		CycleDays:      res.CycleDays,
		RunID:          res.RunID,
		PriceVersion:   res.PriceVersion,
		TrafficVersion: res.TrafficVersion,
		Currency:       res.Currency,
		Disclaimer:     res.Disclaimer,
	}

	tc := res.Totals.Cost
	v.KPIs = []KPI{
		{Label: "预测总成本（中心）", Value: FormatMoney(tc.TotalCost.Base), Sub: "区间 " + FormatMoney(tc.TotalCost.Low) + " – " + FormatMoney(tc.TotalCost.High), Class: "kpi-primary"},
		{Label: "Token 成本", Value: FormatMoney(tc.TokenCost.Base), Sub: "普通输入 + 输出 token"},
		{Label: "缓存成本", Value: FormatMoney(tc.CacheCost.Base), Sub: "缓存写入 + 缓存读取"},
		{Label: "工具调用成本", Value: FormatMoney(tc.ToolCost.Base), Sub: "按工具种类单价 × 调用量"},
		{Label: "周期 Token 总量", Value: FormatTokens(res.Totals.UncachedInputTokens.Base + res.Totals.CacheWriteTokens.Base + res.Totals.CacheReadTokens.Base + res.Totals.OutputTokens.Base), Sub: "含缓存读写与输出"},
		{Label: "周期工具调用", Value: FormatNumber(res.Totals.ToolCalls.Base), Sub: "builtin / external / mcp 合计"},
	}

	for _, e := range res.Budget {
		row := BudgetRow{
			ID:          e.EntryID,
			ScopeLabel:  scopeLabel(e.Scope),
			Ref:         budgetRef(res, e),
			Budget:      FormatMoney(e.BudgetLow) + " – " + FormatMoney(e.BudgetHigh),
			Forecast:    FormatMoney(e.ForecastLow) + " – " + FormatMoney(e.ForecastHigh) + "（中心 " + FormatMoney(e.ForecastBase) + "）",
			Utilization: FormatPctPlain(e.Utilization),
			Status:      statusLabel(e.Status),
			Class:       statusClass(e.Status),
			Message:     e.Message,
		}
		v.BudgetRows = append(v.BudgetRows, row)
		if e.Scope == "total" {
			banner := row
			v.BudgetBanner = &banner
		}
	}

	featureNames := map[string]string{}
	for _, f := range res.Catalog.Features {
		featureNames[f.ID] = f.Name
	}
	v.FeatureChart = FeatureCostChart(res.Slices, featureNames)
	v.SensChart = SensitivityChart(res.Sensitivity.Rows)

	v.FeatureRows = buildDimRows(res, "feature", featureNames)
	v.ModelRows = buildDimRows(res, "model", modelNames(res))
	v.ContextRows = buildContextRows(res)
	v.SliceRows = buildSliceRows(res)
	v.SensRows = buildSensRows(res)
	v.TornadoRows = buildTornadoRows(res)
	v.DeviationRows = buildDeviationRows(res)

	if res.Reconciliation != nil {
		r := res.Reconciliation
		v.HasRecon = true
		v.ReconSummary = []KPI{
			{Label: "最近回填批次", Value: r.LastBatchID, Sub: "周期 " + r.LastCycleID},
			{Label: "回填批次数", Value: FormatNumber(float64(r.BackfillCount)), Sub: "偏差记录 " + FormatNumber(float64(r.DeviationCount)) + " 条"},
			{Label: "最大绝对偏差", Value: FormatPctPlain(r.MaxAbsDeltaPct), Sub: "仅偏差部分进入修正"},
			{Label: "已修正切片", Value: FormatNumber(float64(r.CorrectedSlices)), Sub: map[bool]string{true: "已应用到本结果", false: "未应用"}[r.AppliedToResult]},
		}
	}

	v.PriceVersions = buildPriceVersionRows(priceLog, res.PriceVersion)
	v.TrafficVersions = buildTrafficVersionRows(trafficLog, res.TrafficVersion)
	v.HasVersions = len(v.PriceVersions) > 0 || len(v.TrafficVersions) > 0
	return v
}

func scopeLabel(scope string) string {
	switch scope {
	case "total":
		return "总计"
	case "feature":
		return "功能"
	case "model":
		return "模型"
	case "slice":
		return "功能×模型×上下文"
	default:
		return scope
	}
}

func budgetRef(res *domain.Result, e domain.BudgetEvaluation) string {
	if e.Scope == "total" {
		return "全平台"
	}
	if e.Scope == "feature" {
		for _, f := range res.Catalog.Features {
			if f.ID == e.Ref {
				return f.Name + "（" + f.ID + "）"
			}
		}
	}
	if e.Scope == "model" {
		if mp, ok := res.PriceBook.ModelPrice(e.Ref); ok {
			return mp.DisplayName
		}
	}
	if e.Scope == "slice" {
		for _, s := range res.Slices {
			if s.Key.Key() == e.Ref {
				return s.FeatureName + " / " + s.ModelName + " / " + s.ContextLabel
			}
		}
	}
	return e.Ref
}

func modelNames(res *domain.Result) map[string]string {
	m := map[string]string{}
	for _, mp := range res.PriceBook.Models {
		m[mp.ModelID] = mp.DisplayName
	}
	return m
}

func buildDimRows(res *domain.Result, scope string, names map[string]string) []DimRow {
	acc := map[string]*domain.Range{}
	statusByRef := map[string]domain.BudgetEvaluation{}
	for _, e := range res.Budget {
		if e.Scope == scope {
			statusByRef[e.Ref] = e
		}
	}
	for _, s := range res.Slices {
		var ref string
		switch scope {
		case "feature":
			ref = s.Key.FeatureID
		case "model":
			ref = s.Key.ModelID
		}
		r := acc[ref]
		if r == nil {
			r = &domain.Range{}
			acc[ref] = r
		}
		r.Low += s.Cost.TotalCost.Low
		r.Base += s.Cost.TotalCost.Base
		r.High += s.Cost.TotalCost.High
	}
	refs := make([]string, 0, len(acc))
	for ref := range acc {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	totalBase := res.Totals.Cost.TotalCost.Base
	rows := make([]DimRow, 0, len(refs))
	for _, ref := range refs {
		r := acc[ref]
		name := names[ref]
		if name == "" {
			name = ref
		}
		row := DimRow{
			Name:  name,
			Low:   FormatMoney(r.Low),
			Base:  FormatMoney(r.Base),
			High:  FormatMoney(r.High),
			Share: FormatPctPlain(r.Base / totalBase),
		}
		if e, ok := statusByRef[ref]; ok {
			row.Status = statusLabel(e.Status)
			row.Class = statusClass(e.Status)
		} else {
			row.Status = "—"
			row.Class = "st-none"
		}
		rows = append(rows, row)
	}
	return rows
}

func buildContextRows(res *domain.Result) []DimRow {
	acc := map[string]*domain.Range{}
	labels := map[string]string{}
	for _, t := range res.Catalog.ContextTiers {
		labels[t.ID] = t.Label
	}
	for _, s := range res.Slices {
		r := acc[s.Key.ContextTier]
		if r == nil {
			r = &domain.Range{}
			acc[s.Key.ContextTier] = r
		}
		r.Low += s.Cost.TotalCost.Low
		r.Base += s.Cost.TotalCost.Base
		r.High += s.Cost.TotalCost.High
	}
	tiers := make([]string, 0, len(acc))
	for k := range acc {
		tiers = append(tiers, k)
	}
	sort.Strings(tiers)
	totalBase := res.Totals.Cost.TotalCost.Base
	rows := make([]DimRow, 0, len(tiers))
	for _, id := range tiers {
		r := acc[id]
		rows = append(rows, DimRow{
			Name:   labels[id],
			Detail: id,
			Low:    FormatMoney(r.Low),
			Base:   FormatMoney(r.Base),
			High:   FormatMoney(r.High),
			Share:  FormatPctPlain(r.Base / totalBase),
			Status: "—",
			Class:  "st-none",
		})
	}
	return rows
}

func buildSliceRows(res *domain.Result) []SliceRow {
	rows := make([]SliceRow, 0, len(res.Slices))
	for _, s := range res.Slices {
		row := SliceRow{
			Key:          s.Key.Key(),
			FeatureID:    s.Key.FeatureID,
			FeatureName:  s.FeatureName,
			ModelName:    s.ModelName,
			ContextLabel: s.ContextLabel,
			InputTokens:  FormatTokens(s.UncachedInputTokens.Base + s.CacheWriteTokens.Base + s.CacheReadTokens.Base),
			CacheTokens:  FormatTokens(s.CacheWriteTokens.Base + s.CacheReadTokens.Base),
			OutputTokens: FormatTokens(s.OutputTokens.Base),
			ToolCalls:    FormatNumber(s.ToolCalls.Base),
			TokenCost:    FormatMoney(s.Cost.TokenCost.Base),
			CacheCost:    FormatMoney(s.Cost.CacheCost.Base),
			ToolCost:     FormatMoney(s.Cost.ToolCost.Base),
			TotalBase:    FormatMoney(s.Cost.TotalCost.Base),
			TotalRange:   FormatMoney(s.Cost.TotalCost.Low) + " – " + FormatMoney(s.Cost.TotalCost.High),
			Correction:   "—",
			TrafficTag:   "1.00×",
		}
		if s.TrafficFactor != 1 {
			row.TrafficTag = fmtFactor(s.TrafficFactor) + "×"
		}
		if len(s.CorrectionFactors) > 0 {
			factors := make([]float64, 0, len(s.CorrectionFactors))
			for _, f := range s.CorrectionFactors {
				factors = append(factors, f)
			}
			sort.Float64s(factors)
			row.Correction = fmtFactor(factors[0]) + "–" + fmtFactor(factors[len(factors)-1]) + "×"
		}
		if s.Budget != nil {
			row.Status = statusLabel(s.Budget.Status)
			row.StatusClass = statusClass(s.Budget.Status)
			row.BudgetText = FormatMoney(s.Budget.BudgetHigh)
		} else {
			row.Status = "—"
			row.StatusClass = "st-none"
			row.BudgetText = "未配置"
		}
		rows = append(rows, row)
	}
	return rows
}

func fmtFactor(f float64) string {
	return strings.TrimRight(strings.TrimRight(formatFloat(f, 2), "0"), ".")
}

func formatFloat(f float64, prec int) string {
	return strconv.FormatFloat(f, 'f', prec, 64)
}

func buildSensRows(res *domain.Result) []SensRow {
	rows := make([]SensRow, 0, len(res.Sensitivity.Rows))
	for _, r := range res.Sensitivity.Rows {
		class := "sens-base"
		if r.DeltaPct > 0.01 {
			class = "sens-up"
		} else if r.DeltaPct < -0.01 {
			class = "sens-down"
		}
		rows = append(rows, SensRow{
			Label:     r.Scenario.Label,
			Kind:      r.Scenario.Kind,
			DeltaPct:  FormatPct(r.DeltaPct / 100),
			DeltaCost: FormatMoney(r.DeltaCost),
			Total:     FormatMoney(r.TotalCost.Base),
			Range:     FormatMoney(r.TotalCost.Low) + " – " + FormatMoney(r.TotalCost.High),
			Class:     class,
		})
	}
	return rows
}

func buildTornadoRows(res *domain.Result) []TornadoRow {
	rows := make([]TornadoRow, 0, len(res.Sensitivity.Tornado))
	maxAbs := 1.0
	for _, t := range res.Sensitivity.Tornado {
		if a := absFloat(t.UpDelta); a > maxAbs {
			maxAbs = a
		}
		if a := absFloat(t.DownDelta); a > maxAbs {
			maxAbs = a
		}
	}
	for _, t := range res.Sensitivity.Tornado {
		upW := absFloat(t.UpDelta) / maxAbs * 50
		downW := absFloat(t.DownDelta) / maxAbs * 50
		rows = append(rows, TornadoRow{
			Driver:  t.Driver,
			Shock:   FormatPctPlain(t.ShockPct / 100),
			Down:    FormatMoney(t.DownDelta),
			Up:      FormatMoney(t.UpDelta),
			DownPct: FormatPct(t.DownPct / 100),
			UpPct:   FormatPct(t.UpPct / 100),
			Share:   FormatPctPlain(t.BaseShare),
			BarDown: template.HTML(fmt.Sprintf(`<span class="tbar tbar-down" style="width:%.1f%%"></span>`, downW)),
			BarUp:   template.HTML(fmt.Sprintf(`<span class="tbar tbar-up" style="width:%.1f%%"></span>`, upW)),
		})
	}
	return rows
}

func buildDeviationRows(res *domain.Result) []DeviationRow {
	if res.Reconciliation == nil {
		return nil
	}
	rows := make([]DeviationRow, 0, len(res.Reconciliation.TopDeviations))
	for _, d := range res.Reconciliation.TopDeviations {
		class := "dev-near"
		if absFloat(d.DeltaPct) >= 0.10 {
			class = "dev-far"
		}
		rows = append(rows, DeviationRow{
			Cycle:    d.CycleID,
			Slice:    d.SliceKey.FeatureID + " / " + d.SliceKey.ModelID + " / " + d.SliceKey.ContextTier,
			Metric:   d.Metric,
			Forecast: FormatNumber(d.ForecastBase),
			Actual:   FormatNumber(d.Actual),
			DeltaPct: FormatPct(d.DeltaPct),
			Factor:   fmtFactor(d.CorrectionFactor) + "×",
			Class:    class,
		})
	}
	return rows
}

func buildPriceVersionRows(log domain.PriceVersionLog, current string) []VersionRow {
	rows := make([]VersionRow, 0, len(log.Versions))
	for i := len(log.Versions) - 1; i >= 0; i-- {
		v := log.Versions[i]
		models := make([]string, 0, len(v.Book.Models))
		for _, m := range v.Book.Models {
			models = append(models, m.ModelID)
		}
		rows = append(rows, VersionRow{
			ID:       v.Version,
			At:       v.CreatedAt,
			Operator: v.Operator,
			Reason:   v.Reason,
			Detail:   "模型价格卡：" + strings.Join(models, "、") + "；来源 " + v.Source,
			Current:  v.Version == current,
		})
	}
	return rows
}

func buildTrafficVersionRows(log domain.TrafficVersionLog, current string) []VersionRow {
	rows := make([]VersionRow, 0, len(log.Adjustments))
	for i := len(log.Adjustments) - 1; i >= 0; i-- {
		a := log.Adjustments[i]
		rows = append(rows, VersionRow{
			ID:       a.VersionID,
			At:       a.CreatedAt,
			Operator: a.Operator,
			Reason:   a.Reason,
			Detail:   "范围 " + a.Scope + "；流量系数 " + fmtFactor(a.Factor) + "×；来源 " + a.Source,
			Current:  a.VersionID == current || (current == "" && i == len(log.Adjustments)-1),
		})
	}
	return rows
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
