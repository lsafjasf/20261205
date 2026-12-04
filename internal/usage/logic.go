package usage

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrNoCaliber        = errors.New("生成时点之前没有生效的用量口径")
	ErrInvalidPeriod    = errors.New("统计区间无效")
	ErrNoSupplementData = errors.New("没有晚于基准导出的迟到数据")
	ErrNoBaseExport     = errors.New("生成补充版本前需要先生成基准导出")
)

var functionLabels = map[string]string{
	"assistant": "智能助理",
	"chat":      "智能问答",
	"code":      "代码助手",
	"summary":   "文档摘要",
	"analysis":  "数据分析",
}

func FunctionLabel(id string) string {
	if label, ok := functionLabels[id]; ok {
		return label
	}
	if id == "" || id == "all" {
		return "全部功能"
	}
	return id
}

func TenantInfoFor(id string) TenantInfo {
	switch id {
	case "tenant_alpha":
		return TenantInfo{ID: id, Name: "星澜科技"}
	default:
		return TenantInfo{ID: id, Name: "当前租户"}
	}
}

func NormalizeFilters(f Filters) Filters {
	if strings.TrimSpace(f.Function) == "" {
		f.Function = "all"
	}
	if strings.TrimSpace(f.Model) == "" {
		f.Model = "all"
	}
	return f
}

func ParsePeriod(from, to, timezone string) (Period, error) {
	if timezone == "" {
		timezone = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return Period{}, fmt.Errorf("无效时区 %q: %w", timezone, err)
	}
	start, err := time.ParseInLocation("2006-01-02", from, loc)
	if err != nil {
		return Period{}, fmt.Errorf("%w: 开始日期 %q", ErrInvalidPeriod, from)
	}
	end, err := time.ParseInLocation("2006-01-02", to, loc)
	if err != nil {
		return Period{}, fmt.Errorf("%w: 结束日期 %q", ErrInvalidPeriod, to)
	}
	if end.Before(start) {
		return Period{}, fmt.Errorf("%w: 结束日期早于开始日期", ErrInvalidPeriod)
	}
	if end.Sub(start) > 366*24*time.Hour {
		return Period{}, fmt.Errorf("%w: 单次导出区间不得超过 366 天", ErrInvalidPeriod)
	}
	return Period{From: from, To: to, Timezone: timezone}, nil
}

func (p Period) bounds() (time.Time, time.Time, error) {
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	start, err := time.ParseInLocation("2006-01-02", p.From, loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	end, err := time.ParseInLocation("2006-01-02", p.To, loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return start, end.AddDate(0, 0, 1), nil
}

func (p Period) Contains(at time.Time) bool {
	start, end, err := p.bounds()
	if err != nil {
		return false
	}
	return !at.Before(start) && at.Before(end)
}

func (p Period) Matches(other Period) bool {
	return p.From == other.From && p.To == other.To && p.Timezone == other.Timezone
}

func selectCaliber(versions []CaliberVersion, at time.Time) (CaliberVersion, error) {
	ordered := make([]CaliberVersion, len(versions))
	copy(ordered, versions)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].EffectiveFrom.Before(ordered[j].EffectiveFrom)
	})
	var selected *CaliberVersion
	for i := range ordered {
		if !ordered[i].EffectiveFrom.After(at) {
			selected = &ordered[i]
		}
	}
	if selected == nil {
		return CaliberVersion{}, ErrNoCaliber
	}
	return *selected, nil
}

func snapshotCaliber(v CaliberVersion, boundAt time.Time) CaliberSnapshot {
	rules := make(map[string]string, len(v.Rules))
	for key, value := range v.Rules {
		rules[key] = value
	}
	return CaliberSnapshot{
		Version:       v.Version,
		Label:         v.Label,
		EffectiveFrom: v.EffectiveFrom,
		BoundAt:       boundAt,
		Timezone:      v.Timezone,
		Currency:      v.Currency,
		Rates:         v.Rates,
		Rules:         rules,
		SelectionRule: "按生成时点 boundAt 选择 effectiveFrom 不晚于 boundAt 的最新版本，并冻结为本次导出快照。",
	}
}

func withinPeriod(e Event, start, end time.Time) bool {
	return !e.OccurredAt.Before(start) && e.OccurredAt.Before(end)
}

func matchesFilters(e Event, f Filters) bool {
	if f.Function != "" && f.Function != "all" && e.Function != f.Function {
		return false
	}
	if f.Model != "" && f.Model != "all" && e.Model != f.Model {
		return false
	}
	return true
}

func roundMicros(tokens, ratePerK int64) int64 {
	if tokens <= 0 || ratePerK <= 0 {
		return 0
	}
	return (tokens*ratePerK + 500) / 1000
}

func applyRates(m *Metrics, rates CaliberRates) {
	m.CallCostMicros = m.Calls * rates.CallMicros
	uncachedInput := m.InputTokens - m.CachedTokens
	if uncachedInput < 0 {
		uncachedInput = 0
	}
	m.TokenCostMicros = roundMicros(uncachedInput, rates.InputMicrosPerK) +
		roundMicros(m.OutputTokens, rates.OutputMicrosPerK)
	m.CacheCostMicros = roundMicros(m.CachedTokens, rates.CacheMicrosPerK)
	m.TotalCostMicros = m.CallCostMicros + m.TokenCostMicros + m.CacheCostMicros + m.ToolCostMicros
}

func metricFromEvent(e Event) Metrics {
	return Metrics{
		Calls:          e.Calls,
		InputTokens:    e.InputTokens,
		OutputTokens:   e.OutputTokens,
		TotalTokens:    e.InputTokens + e.OutputTokens,
		CachedTokens:   e.CachedTokens,
		ToolCalls:      e.ToolCalls,
		ToolCostMicros: e.ToolCostMicros,
	}
}

type aggregateResult struct {
	Summary Metrics
	Rows    []UsageRow
}

func aggregateEvents(tenantID string, events []Event, period Period, filters Filters, rates CaliberRates) (aggregateResult, error) {
	loc, err := time.LoadLocation(period.Timezone)
	if err != nil {
		return aggregateResult{}, err
	}
	start, end, err := period.bounds()
	if err != nil {
		return aggregateResult{}, err
	}
	type key struct {
		Date     string
		Function string
		Model    string
	}
	buckets := make(map[key]*UsageRow)
	order := make([]key, 0)
	for _, e := range events {
		if e.TenantID != tenantID || !withinPeriod(e, start, end) || !matchesFilters(e, filters) {
			continue
		}
		k := key{
			Date:     e.OccurredAt.In(loc).Format("2006-01-02"),
			Function: e.Function,
			Model:    e.Model,
		}
		row, ok := buckets[k]
		if !ok {
			row = &UsageRow{
				Date:         k.Date,
				Function:     k.Function,
				FunctionName: FunctionLabel(k.Function),
				Model:        k.Model,
			}
			buckets[k] = row
			order = append(order, k)
		}
		row.Metrics.add(metricFromEvent(e))
	}
	result := aggregateResult{Rows: make([]UsageRow, 0, len(order))}
	for _, k := range order {
		row := buckets[k]
		applyRates(&row.Metrics, rates)
		result.Rows = append(result.Rows, *row)
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		if result.Rows[i].Date != result.Rows[j].Date {
			return result.Rows[i].Date < result.Rows[j].Date
		}
		if result.Rows[i].Function != result.Rows[j].Function {
			return result.Rows[i].Function < result.Rows[j].Function
		}
		return result.Rows[i].Model < result.Rows[j].Model
	})
	for _, row := range result.Rows {
		result.Summary.add(row.Metrics)
	}
	return result, nil
}
