package router

import (
	"fmt"
	"strings"
	"time"

	"modelpanel/internal/domain"
)

// attemptCandidates 按评估顺序调用通过闸门的候选，直到成功或全部失败。
func (e *Engine) attemptCandidates(
	rec *domain.RouteRecord,
	cfg domain.Config,
	states []*traceState,
	req domain.ChatRequest,
	safety domain.Classification,
	now time.Time,
	started time.Time,
) {
	sawFault := false
	lastFault := ""
	lastFaultRuleIdx := -1

	for _, st := range states {
		if len(st.blocks) > 0 {
			// 静态闸门未过：轨迹结果已在评估阶段标记，不发起调用。
			continue
		}
		st.tr.Attempted = true
		resp, mockErr := e.mock.Complete(st.model, req, st.tr.Estimated, safety)
		if mockErr != nil {
			sawFault = true
			st.tr.Outcome = domain.CandCallFailed
			st.tr.MockError = mockErr
			st.tr.LatencyMS = st.model.Mock.LatencyMS
			actual := fmt.Sprintf("本地 mock 调用 %s 失败：HTTP %d %s — %s", st.model.ID, mockErr.HTTPStatus, mockErr.Code, mockErr.Message)
			lastFault = actual
			ruleName := "故障降级"
			if r, ok := domain.FindRule(cfg, "R-FAULT-01"); ok {
				ruleName = r.Name
			}
			rec.TriggeredRules = append(rec.TriggeredRules, domain.TriggeredRule{
				RuleID:       "R-FAULT-01",
				RuleName:     ruleName,
				Kind:         domain.RuleKindDegradation,
				FromModel:    st.model.ID,
				ReasonCode:   mockErr.Code,
				ActualReason: actual,
				Detail:       fmt.Sprintf("候选 %s 通过全部静态闸门后 mock 返回故障，失败调用不计费", st.model.ID),
				At:           now.Format(time.RFC3339),
			})
			lastFaultRuleIdx = len(rec.TriggeredRules) - 1
			continue
		}

		// 成功选中。
		st.tr.Selected = true
		st.tr.Outcome = domain.CandSelected
		usage := resp.Usage
		st.tr.ActualUsage = &usage
		st.tr.ActualCost = resp.CostUSD
		st.tr.LatencyMS = resp.LatencyMS
		rec.Response = resp
		rec.SelectedModelID = st.model.ID
		rec.SelectedModelName = st.model.Name
		if lastFaultRuleIdx >= 0 {
			rec.TriggeredRules[lastFaultRuleIdx].ToModel = st.model.ID
		}

		actualCost := resp.CostUSD
		rec.Budget.ActualCostUSD = actualCost
		rec.Budget.EstimatedCostUSD = st.tr.EstimatedCost
		rec.Budget.InputTokens = usage.InputTokens
		rec.Budget.OutputTokens = usage.OutputTokens
		rec.Budget.TenantSpentAfterUSD = domain.RoundMoney(rec.Budget.TenantSpentBeforeUSD + actualCost)
		rec.Budget.RemainingRequestUSD = domain.RoundMoney(rec.Budget.RequestMaxUSD - actualCost)
		rec.Budget.WithinRequestBudget = actualCost <= rec.Budget.RequestMaxUSD+1e-9
		rec.Budget.WithinTenantBudget = rec.Budget.TenantSpentAfterUSD <= rec.Budget.TenantDailyMaxUSD+1e-9

		sawBudgetSkip := hasBlockGate(states, "budget")
		sawSafetySkip := safety.Class == "sensitive" && hasBlockGate(states, "safety")
		sawRoleSkip := hasBlockGate(states, "role")
		reasonCode := decideReasonCode(req, st.model.ID, sawFault, sawBudgetSkip, sawSafetySkip)
		rec.ReasonCode = reasonCode
		rec.RoutingReason = buildRoutingReason(cfg, req, st.model, reasonCode, rec, sawRoleSkip, sawBudgetSkip, sawSafetySkip, sawFault, lastFault)

		rec.Status = domain.StatusRouted
		rec.HTTPStatus = 200
		rec.Candidates = tracesToValues(states)
		rec.DurationMS = time.Since(started).Milliseconds()
		return
	}

	// 没有任何候选成功。
	rec.Candidates = tracesToValues(states)
	rec.DurationMS = time.Since(started).Milliseconds()
	switch {
	case sawFault:
		rec.Status = domain.StatusNoCandidate
		rec.HTTPStatus = 503
		rec.ReasonCode = domain.ReasonAllCandidatesFailed
		rec.RoutingReason = fmt.Sprintf("配置 %s 下所有通过闸门的候选都在本地 mock 调用阶段失败，最后一个实际故障原因：%s。请检查 mock 故障配置或稍后重试。", cfg.Version, lastFault)
	case allCandidatesBudgetBlocked(states):
		rec.Status = domain.StatusNoCandidate
		rec.HTTPStatus = 402
		rec.ReasonCode = domain.ReasonBudgetExhausted
		rec.RoutingReason = fmt.Sprintf("配置 %s 下没有候选能满足预算边界：请求预算 $%.6f，租户日上限 $%.2f 已用 $%.6f、剩余 $%.6f；预算规则 R-BUDGET-01 拦截了全部候选。",
			cfg.Version, rec.Budget.RequestMaxUSD, rec.Budget.TenantDailyMaxUSD, rec.Budget.TenantSpentBeforeUSD, rec.Budget.TenantRemainingBefore)
	default:
		rec.Status = domain.StatusNoCandidate
		rec.HTTPStatus = 422
		rec.ReasonCode = domain.ReasonNoEligibleCandidate
		rec.RoutingReason = fmt.Sprintf("配置 %s 下没有候选通过安全/权限/启用边界；本次请求的安全分类为 %s，要求 safety_tier=%s。", cfg.Version, rec.Safety.Class, rec.Safety.RequiredTier)
	}
}

func hasBlockGate(states []*traceState, gate string) bool {
	for _, st := range states {
		for _, g := range st.blocks {
			if g.Gate == gate {
				return true
			}
		}
	}
	return false
}

// allCandidatesBudgetBlocked 报告每个候选是否都被预算闸门拦截
// （允许同一候选还带角色/安全拦截，例如高权限模型对当前角色不可见）。
func allCandidatesBudgetBlocked(states []*traceState) bool {
	if len(states) == 0 {
		return false
	}
	for _, st := range states {
		budgetBlocked := false
		for _, g := range st.blocks {
			if g.Gate == "budget" && !g.Passed {
				budgetBlocked = true
				break
			}
		}
		if !budgetBlocked {
			return false
		}
	}
	return true
}

func decideReasonCode(req domain.ChatRequest, winnerID string, sawFault, sawBudgetSkip, sawSafetySkip bool) string {
	switch {
	case sawFault:
		return domain.ReasonFaultDegradation
	case sawBudgetSkip:
		return domain.ReasonBudgetDegradation
	case sawSafetySkip:
		return domain.ReasonSafetyReroute
	case req.ForceModel == winnerID:
		return domain.ReasonForcedWithinBoundary
	default:
		return domain.ReasonPolicyPreferred
	}
}

// buildRoutingReason 生成面板与 JSON 共用的“为何使用该模型”自然语言理由。
func buildRoutingReason(
	cfg domain.Config,
	req domain.ChatRequest,
	winner domain.Model,
	reasonCode string,
	rec *domain.RouteRecord,
	sawRoleSkip, sawBudgetSkip, sawSafetySkip, sawFault bool,
	lastFault string,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "本次请求使用配置版本 %s（revision %d，指纹 %s）。", cfg.Version, cfg.Revision, domain.ShortChecksum(rec.ConfigChecksum))
	fmt.Fprintf(&b, "调用方角色为 %s，安全分类为 %s。", req.Role, rec.Safety.Class)

	switch reasonCode {
	case domain.ReasonPolicyPreferred:
		fmt.Fprintf(&b, "按优先级排序并通过启用/权限/安全/预算全部闸门后，%s（%s，优先级 %d）是排名最高的可用候选，本地 mock 直接返回成功，未触发降级规则。", winner.Name, winner.ID, winner.Priority)
		if sawRoleSkip {
			b.WriteString("更高优先级的候选因角色权限不足被 R-PERM-01 拦截，已在候选评估表中列出。")
		}
	case domain.ReasonForcedWithinBoundary:
		fmt.Fprintf(&b, "用户指定模型 %s 在权限与安全边界内，引擎按指定路由到 %s 并由本地 mock 响应。", req.ForceModel, winner.Name)
	case domain.ReasonFaultDegradation:
		fmt.Fprintf(&b, "首选候选的本地 mock 调用发生故障，触发降级规则 R-FAULT-01，实际降级原因：%s。引擎沿候选顺序切换到健康候选 %s（%s）并成功响应。", lastFault, winner.Name, winner.ID)
	case domain.ReasonBudgetDegradation:
		fmt.Fprintf(&b, "预算规则 R-BUDGET-01 拦截了预估费用超出请求预算或租户剩余的候选，实际预算对比见各候选闸门明细；最终改选可负担的 %s（%s），其预估费用 $%.6f。", winner.Name, winner.ID, rec.Budget.EstimatedCostUSD)
	case domain.ReasonSafetyReroute:
		fmt.Fprintf(&b, "请求命中敏感关键词 %v，安全边界 R-SAFE-01 要求 safety_tier>=%s，低等级候选被拦截；最终由满足严格安全等级的 %s（%s）承接，mock 返回合规兜底内容。", rec.Safety.MatchedKeywords, rec.Safety.RequiredTier, winner.Name, winner.ID)
	}

	fmt.Fprintf(&b, "本次实际消耗预算 $%.6f（输入 %d / 输出 %d tokens，按配置单价计算）；请求预算上限 $%.6f，扣费后请求预算剩余 $%.6f；租户日预算上限 $%.2f，请求前已用 $%.6f、剩余 $%.6f。",
		rec.Budget.ActualCostUSD, rec.Budget.InputTokens, rec.Budget.OutputTokens,
		rec.Budget.RequestMaxUSD, rec.Budget.RemainingRequestUSD,
		rec.Budget.TenantDailyMaxUSD, rec.Budget.TenantSpentBeforeUSD, rec.Budget.TenantRemainingBefore)
	if len(rec.TriggeredRules) == 0 {
		b.WriteString(" 本次没有触发任何降级或边界拦截规则。")
	}
	return b.String()
}
