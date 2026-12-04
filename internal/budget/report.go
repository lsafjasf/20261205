package budget

import (
	"fmt"
	"math"
	"time"
)

// categoryMeta is the fixed, ordered taxonomy shown on the budget page.
func categoryMeta() []CategoryStat {
	return []CategoryStat{
		{
			Category: CategoryRetry, Label: "重试",
			Note: "退避重试消耗；重试后成功不计入失败，但会增加延迟与负载",
		},
		{
			Category: CategoryTimeout, Label: "超时",
			Note: "超过 context 超时时间，直接拉低可用性，建议调整超时与重试预算",
		},
		{
			Category: CategorySchema, Label: "Schema 错误",
			Note: "响应不符合约定 Schema，属于契约缺陷，重试无效，需修复 Mock/模型输出",
		},
		{
			Category: CategoryCancel, Label: "用户取消",
			Note: "用户主动取消，通常不计入服务错误预算，但反映体验与请求时长问题",
		},
	}
}

// Snapshot computes the categorized budget report at time now.
func (l *Ledger) Snapshot(now time.Time) Report {
	events := l.Events()
	cutoff := now.Add(-Window)

	cats := categoryMeta()
	index := make(map[Category]*CategoryStat, len(cats))
	for i := range cats {
		index[cats[i].Category] = &cats[i]
	}

	var total, success, canceled, failed, retryRecovered int
	var circuitRejects, degradedServed, consumedUnits int

	for _, ev := range events {
		if ev.Time.Before(cutoff) {
			continue
		}
		switch ev.Kind {
		case KindCircuitReject:
			circuitRejects++
		case KindRetryAttempt:
			if c := index[ev.Category]; c != nil {
				c.Events++
			}
		case KindTerminal:
			total++
			if ev.Category != "" {
				if c := index[ev.Category]; c != nil {
					c.Terminal++
					c.Events++
				}
			}
			if ev.Retries > 0 {
				if c := index[CategoryRetry]; c != nil {
					c.RetryAttempts += ev.Retries
				}
			}
			switch ev.Outcome {
			case "success":
				success++
				if ev.Retries > 0 {
					retryRecovered++
				}
				if ev.Degraded {
					degradedServed++
				}
			case "canceled":
				canceled++
			case "failed":
				failed++
				switch ev.Category {
				case CategoryRetry, CategoryTimeout, CategorySchema:
					consumedUnits++
					if c := index[ev.Category]; c != nil {
						c.BudgetUnits++
					}
				}
			}
		}
	}

	sloDenominator := total - canceled
	availabilityOverall := ratio(success, total)
	availabilitySLO := ratio(success, sloDenominator)
	budgetAllowed := (1 - SLOTarget) * float64(sloDenominator)
	budgetRemaining := round2(budgetAllowed - float64(consumedUnits))
	burnRatio := 0.0
	if budgetAllowed > 0 {
		burnRatio = float64(consumedUnits) / budgetAllowed
	}

	status := BudgetStatusHealthy
	if consumedUnits > 0 {
		switch {
		case budgetAllowed-float64(consumedUnits) < 0:
			status = BudgetStatusExhausted
		case burnRatio >= 0.5:
			status = BudgetStatusWarning
		}
	}

	for i := range cats {
		c := &cats[i]
		c.ImpactPP = float64(c.Terminal) / float64(maxInt(total, 1)) * 100
		if consumedUnits > 0 && c.BudgetUnits > 0 {
			c.BudgetShare = float64(c.BudgetUnits) / float64(consumedUnits)
			c.BudgetPercent = c.BudgetShare * 100
		}
	}

	recent := make([]Event, 0, RecentLimit)
	for i := len(events) - 1; i >= 0 && len(recent) < RecentLimit; i-- {
		if !events[i].Time.Before(cutoff) {
			recent = append(recent, events[i])
		}
	}

	report := Report{
		GeneratedAt:         now,
		WindowSeconds:       WindowSeconds,
		SLOTarget:           SLOTarget,
		Received:            total + circuitRejects,
		Total:               total,
		Success:             success,
		Canceled:            canceled,
		Failed:              failed,
		RetryRecovered:      retryRecovered,
		CircuitRejects:      circuitRejects,
		DegradedServed:      degradedServed,
		AvailabilityOverall: availabilityOverall,
		AvailabilitySLO:     availabilitySLO,
		BudgetAllowed:       round2(budgetAllowed),
		BudgetConsumed:      consumedUnits,
		BudgetRemaining:     budgetRemaining,
		BurnRatio:           burnRatio,
		BudgetStatus:        status,
		Categories:          cats,
		Recent:              recent,
	}
	report.ImpactSummary = BuildImpactSummary(cats, report)
	return report
}

// Budget status values shared with the UI and advisor.
const (
	BudgetStatusHealthy   = "healthy"
	BudgetStatusWarning   = "warning"
	BudgetStatusExhausted = "exhausted"
)

func ratio(numerator, denominator int) float64 {
	if denominator <= 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Percent formats a 0..1 ratio as a percentage with two decimals.
func Percent(v float64) string {
	return fmt.Sprintf("%.2f%%", v*100)
}

// StatusLabel maps the machine status to Chinese copy.
func StatusLabel(status string) string {
	switch status {
	case BudgetStatusWarning:
		return "消耗偏快"
	case BudgetStatusExhausted:
		return "预算耗尽"
	default:
		return "预算健康"
	}
}

// BuildImpactSummary turns the aggregated categories into human-readable
// availability impact lines (local rules, no model call).
func BuildImpactSummary(cats []CategoryStat, r Report) []string {
	if r.Total == 0 && r.CircuitRejects == 0 {
		return []string{"暂无请求数据：点击页面上的场景按钮或运行全类型演练生成数据。"}
	}
	lines := make([]string, 0, 6)
	for _, c := range cats {
		switch c.Category {
		case CategoryRetry:
			if c.Terminal > 0 || c.RetryAttempts > 0 {
				lines = append(lines, fmt.Sprintf(
					"重试：%d 个请求重试耗尽，累计 %d 次重试尝试，其中 %d 个请求经重试恢复；重试成功不计入失败预算，但退避会放大尾延迟与下游压力。",
					c.Terminal, c.RetryAttempts, r.RetryRecovered))
			}
		case CategoryTimeout:
			if c.Terminal > 0 {
				lines = append(lines, fmt.Sprintf(
					"超时：%d 个请求超过 context 超时（150ms）被终止，对整体可用性影响 %.2f pp；建议放宽超时或减少重试次数。",
					c.Terminal, c.ImpactPP))
			}
		case CategorySchema:
			if c.Terminal > 0 {
				lines = append(lines, fmt.Sprintf(
					"Schema 错误：%d 个响应未通过 encoding/json 约定校验，占可用性影响 %.2f pp；属于契约缺陷，重试无效，需修复本地 Mock/模型输出。",
					c.Terminal, c.ImpactPP))
			}
		case CategoryCancel:
			if c.Terminal > 0 {
				lines = append(lines, fmt.Sprintf(
					"用户取消：%d 个请求由用户主动取消（context.Canceled），占比 %.2f pp；按 SLO 口径剔除取消后评估，不计入错误预算。",
					c.Terminal, c.ImpactPP))
			}
		}
	}
	lines = append(lines, fmt.Sprintf(
		"综合：窗口内可用性（含取消）为 %s，剔除用户取消后的 SLO 可用性为 %s（目标 %.0f%%）；错误预算已消耗 %d / %.2f 个允许错误，燃烧率 %.2f%%，状态：%s。",
		Percent(r.AvailabilityOverall), Percent(r.AvailabilitySLO), r.SLOTarget*100,
		r.BudgetConsumed, r.BudgetAllowed, r.BurnRatio*100, StatusLabel(r.BudgetStatus)))
	return lines
}
