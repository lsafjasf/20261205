// Package advisor turns ledger and circuit state into deterministic,
// local-rule suggestions. It never calls a model: the "降级建议" required by
// the task is produced by explicit thresholds over observed categories.
package advisor

import (
	"fmt"
	"time"

	"ebudget/internal/budget"
	"ebudget/internal/circuit"
	"ebudget/internal/model"
)

// Suggestion is one card rendered on both pages.
type Suggestion struct {
	ID       string `json:"id"`
	Severity string `json:"severity"` // critical | warning | info
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Action   string `json:"action"`
}

const noTrafficDetail = "错误预算台账为空。可点击场景按钮执行重试/超时/Schema/取消四类请求，或运行全类型演练。"

func noTraffic() Suggestion {
	return Suggestion{
		ID: "no-traffic", Severity: "info", Title: "暂无观测数据",
		Detail: noTrafficDetail,
		Action: "在错误预算页运行「全类型演练」",
	}
}

func category(r budget.Report, c budget.Category) *budget.CategoryStat {
	for i := range r.Categories {
		if r.Categories[i].Category == c {
			return &r.Categories[i]
		}
	}
	return nil
}

// ForBudget builds suggestions for the error-budget page.
func ForBudget(r budget.Report) []Suggestion {
	if r.Total == 0 && r.CircuitRejects == 0 {
		return []Suggestion{noTraffic()}
	}
	out := make([]Suggestion, 0, 6)

	switch r.BudgetStatus {
	case budget.BudgetStatusExhausted:
		out = append(out, Suggestion{
			ID: "budget-exhausted", Severity: "critical", Title: "错误预算已耗尽",
			Detail: fmt.Sprintf("窗口内已消耗 %d 个预算单位，而 99%% SLO 允许约 %.2f 个错误（燃烧率 %.0f%%）；可用性已跌破目标。",
				r.BudgetConsumed, r.BudgetAllowed, r.BurnRatio*100),
			Action: "前往可用性页检查熔断状态，必要时设置带到期时间的人工覆盖",
		})
	case budget.BudgetStatusWarning:
		out = append(out, Suggestion{
			ID: "budget-burn-fast", Severity: "warning", Title: "预算消耗偏快",
			Detail: fmt.Sprintf("已消耗 %d / %.2f 个允许错误，燃烧率 %.0f%%，按当前速率预算将很快耗尽。",
				r.BudgetConsumed, r.BudgetAllowed, r.BurnRatio*100),
			Action: "关注超时与 Schema 分类，必要时收紧重试或切换降级",
		})
	}

	if s := category(r, budget.CategorySchema); s != nil && s.Terminal > 0 {
		out = append(out, Suggestion{
			ID: "schema-contract", Severity: "critical", Title: "Schema 契约缺陷",
			Detail: fmt.Sprintf("%d 个响应不符合约定 Schema（encoding/json 校验失败）。这类错误重试无效，继续重试只会放大负载。", s.Terminal),
			Action: "修复本地 Mock/模型输出契约，或在 Mock 配置中切回 ok 模式",
		})
	}
	if s := category(r, budget.CategoryTimeout); s != nil && s.Terminal > 0 {
		out = append(out, Suggestion{
			ID: "timeout-tuning", Severity: "warning", Title: "超时占比升高",
			Detail: fmt.Sprintf("%d 个请求触发 context 超时（150ms 截止），可用性影响 %.2f pp。", s.Terminal, s.ImpactPP),
			Action: "评估调大超时预算、减少重试次数，或对慢请求启用降级兜底",
		})
	}
	if s := category(r, budget.CategoryRetry); s != nil && s.Terminal > 0 {
		out = append(out, Suggestion{
			ID: "retry-exhausted", Severity: "warning", Title: "重试耗尽",
			Detail: fmt.Sprintf("%d 个请求经 %d 次重试后仍失败；退避累计放大了尾延迟与下游压力。", s.Terminal, s.RetryAttempts),
			Action: "检查 Mock/模型 503 注入来源，连续失败达到阈值时应触发降级或暂停",
		})
	}
	if r.CircuitRejects > 0 {
		out = append(out, Suggestion{
			ID: "circuit-rejects", Severity: "warning", Title: "断路器正在拦截请求",
			Detail: fmt.Sprintf("窗口内 %d 个新请求被开路断路器快速拒绝，未再压向下游。", r.CircuitRejects),
			Action: "在可用性页观察冷却与稳定窗口，恢复后自动闭合",
		})
	}
	if r.RetryRecovered > 0 {
		out = append(out, Suggestion{
			ID: "retry-recovered", Severity: "info", Title: "重试已恢复部分请求",
			Detail: fmt.Sprintf("%d 个请求在退避重试后成功，未计入终端失败预算。", r.RetryRecovered),
			Action: "保持有限重试预算，并监控重试次数带来的延迟放大",
		})
	}
	if s := category(r, budget.CategoryCancel); s != nil && s.Terminal > 0 {
		out = append(out, Suggestion{
			ID: "user-cancel", Severity: "info", Title: "存在用户取消",
			Detail: fmt.Sprintf("%d 个请求被用户主动取消（context.Canceled），按 SLO 口径不计入错误预算。", s.Terminal),
			Action: "结合 P95 时长排查是否因等待过久导致用户放弃",
		})
	}
	if r.DegradedServed > 0 {
		out = append(out, Suggestion{
			ID: "degraded-served", Severity: "info", Title: "降级兜底已生效",
			Detail: fmt.Sprintf("%d 个请求由本地 Mock 兜底响应，服务保持可用。", r.DegradedServed),
			Action: "等待真实模型恢复并通过稳定窗口后自动切回正常链路",
		})
	}
	if len(out) == 0 {
		out = append(out, Suggestion{
			ID: "healthy", Severity: "info", Title: "预算与链路正常",
			Detail: "窗口内没有终端失败，四类错误均无消耗。",
			Action: "可运行演练验证分类与熔断流程",
		})
	}
	return out
}

// ForAvailability builds suggestions for the availability/circuit page.
func ForAvailability(s circuit.Snapshot, r budget.Report, m model.Config) []Suggestion {
	if r.Total == 0 && r.CircuitRejects == 0 && !s.OverrideActive {
		return []Suggestion{noTraffic()}
	}
	out := make([]Suggestion, 0, 6)

	if s.OverrideActive && s.Override != nil {
		out = append(out, Suggestion{
			ID: "override-active", Severity: "info", Title: "人工覆盖生效中",
			Detail: fmt.Sprintf("模式 %s；原因：%s；到期时间 %s（%s）。到期后自动恢复自动策略。",
				s.Override.Mode, orDash(s.Override.Reason),
				s.Override.ExpiresAt.Format("2006-01-02 15:04:05"),
				remainingHuman(time.Until(s.Override.ExpiresAt))),
			Action: "到期自动恢复，或点击「清除覆盖」立即交还自动熔断",
		})
	}

	switch s.EffectiveState {
	case "open", "override_pause":
		if s.EffectiveState == "open" {
			out = append(out, Suggestion{
				ID: "circuit-open", Severity: "critical", Title: "已暂停新请求（断路器开路）",
				Detail: fmt.Sprintf("连续失败 %d 次达到暂停阈值 %d；冷却剩余 %.1fs，之后进入半开试探与稳定窗口。",
					s.ConsecutiveFailures, s.Config.PauseAfter, float64(s.CooldownRemainingMS)/1000),
				Action: "点击「恢复演练」驱动冷却 + 稳定窗口，或设置人工覆盖",
			})
		}
	case "degraded", "override_degrade":
		out = append(out, Suggestion{
			ID: "circuit-degraded", Severity: "warning", Title: "降级服务中（本地 Mock 兜底）",
			Detail: fmt.Sprintf("连续失败 %d 次达到降级阈值 %d；新请求由本地 Mock 返回兜底结果，真实探针恢复并满足稳定窗口后闭合。",
				s.ConsecutiveFailures, s.Config.DegradeAfter),
			Action: "修复 Mock/模型故障后点击「发送 1 次探针」或「恢复演练」",
		})
	case "half_open":
		out = append(out, Suggestion{
			ID: "circuit-half-open", Severity: "info", Title: "恢复试探 · 稳定窗口",
			Detail: fmt.Sprintf("已稳定成功 %d/%d 次，窗口剩余 %.1fs；满足次数且窗口时长后自动闭合。",
				s.StableSuccesses, s.Config.StableMinRequests, float64(s.StableRemainingMS)/1000),
			Action: "保持 Mock 正常，等待稳定窗口结束",
		})
	case "closed", "override_healthy":
		out = append(out, Suggestion{
			ID: "circuit-closed", Severity: "info", Title: "断路器闭合 · 正常服务",
			Detail: "请求正常发往本地 Mock 模型；连续失败达到阈值时会先降级、再暂停。",
			Action: "可使用故障注入与演练按钮验证降级/恢复流程",
		})
	}

	if m.Mode != model.ModeOK {
		out = append(out, Suggestion{
			ID: "mock-fault", Severity: "warning", Title: "本地 Mock 处于故障模式",
			Detail: fmt.Sprintf("Mock 模式=%s，基础延迟=%dms；探针会真实产生对应类型事件。", m.Mode, m.LatencyMS),
			Action: "在 Mock 故障注入卡片切回 ok 并应用",
		})
	}
	if r.BudgetStatus == budget.BudgetStatusExhausted {
		out = append(out, Suggestion{
			ID: "budget-exhausted", Severity: "critical", Title: "错误预算已耗尽",
			Detail: fmt.Sprintf("已消耗 %d 预算单位，燃烧率 %.0f%%；可用性页与预算页数据联动。", r.BudgetConsumed, r.BurnRatio*100),
			Action: "优先处置 Schema/超时分类，必要时人工覆盖暂停",
		})
	}
	return out
}

func orDash(s string) string {
	if s == "" {
		return "（未填写）"
	}
	return s
}

func remainingHuman(d time.Duration) string {
	if d <= 0 {
		return "已到期"
	}
	secs := int(d.Seconds())
	h := secs / 3600
	m := (secs % 3600) / 60
	sec := secs % 60
	if h > 0 {
		return fmt.Sprintf("剩余 %d 小时 %d 分", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("剩余 %d 分 %d 秒", m, sec)
	}
	return fmt.Sprintf("剩余 %d 秒", sec)
}
