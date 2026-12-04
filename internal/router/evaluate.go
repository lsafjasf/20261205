package router

import (
	"fmt"
	"time"

	"modelpanel/internal/domain"
)

// evaluateCandidates 对全部候选做静态闸门评估，返回带轨迹的状态列表（按评估顺序）。
func (e *Engine) evaluateCandidates(
	cfg domain.Config,
	req domain.ChatRequest,
	text string,
	roleRank int,
	safety domain.Classification,
	requiredSafety int,
	requestMax float64,
	remainingTenant float64,
	now time.Time,
	rec *domain.RouteRecord,
) []*traceState {
	_ = now
	ordered := priorityOrder(cfg)
	eval := make([]domain.Model, 0, len(ordered)+1)
	if req.ForceModel != "" {
		if m, ok := domain.FindModel(cfg, req.ForceModel); ok {
			eval = append(eval, m)
		}
	}
	for _, m := range ordered {
		if m.ID == req.ForceModel {
			continue
		}
		eval = append(eval, m)
	}

	states := make([]*traceState, 0, len(eval))
	for idx, m := range eval {
		est := domain.EstimateTokens(text, m, req.MaxOutputTokens)
		estCost := domain.CostOf(m.Price, est)
		tr := domain.CandidateTrace{
			Rank:            idx + 1,
			EvaluationOrder: idx + 1,
			ModelID:         m.ID,
			ModelName:       m.Name,
			Tier:            m.Tier,
			Priority:        m.Priority,
			MinRole:         m.MinRole,
			SafetyTier:      m.SafetyTier,
			Estimated:       est,
			EstimatedCost:   estCost,
			Gates:           []domain.GateResult{},
			Outcome:         domain.CandNotReached,
		}
		st := &traceState{tr: tr, model: m}

		// 1) 启用状态闸门。
		if m.Enabled {
			tr.Gates = append(tr.Gates, domain.GateResult{Gate: "enabled", Passed: true, Code: "enabled", Detail: "模型在配置中启用"})
		} else {
			g := domain.GateResult{Gate: "enabled", Passed: false, Code: "model_disabled", RuleID: "R-ENABLED-01", Detail: fmt.Sprintf("模型 %s 在当前配置中 enabled=false", m.ID)}
			tr.Gates = append(tr.Gates, g)
			st.blocks = append(st.blocks, g)
			tr.Outcome = domain.CandSkippedEnabled
			tr.ReasonCode = "model_disabled"
			tr.Reason = g.Detail
		}

		// 2) 权限边界闸门。
		minRank := domain.RoleRank(cfg, m.MinRole)
		if roleRank >= minRank || !domain.RuleEnabled(cfg, "R-PERM-01") {
			tr.Gates = append(tr.Gates, domain.GateResult{Gate: "role", Passed: true, Code: "role_ok", Detail: fmt.Sprintf("角色 %s 等级 %d >= 模型要求 %s 等级 %d", req.Role, roleRank, m.MinRole, minRank)})
		} else {
			g := domain.GateResult{Gate: "role", Passed: false, Code: "permission_denied", RuleID: "R-PERM-01",
				Detail: fmt.Sprintf("当前角色 %s（等级 %d）低于模型 %s 要求的 %s（等级 %d）", req.Role, roleRank, m.ID, m.MinRole, minRank)}
			tr.Gates = append(tr.Gates, g)
			st.blocks = append(st.blocks, g)
			tr.Outcome = domain.CandSkippedRole
			tr.ReasonCode = domain.ReasonPermissionSkip
			tr.Reason = g.Detail
		}

		// 3) 安全边界闸门（仅敏感请求触发）。
		if safety.Class != "sensitive" || domain.SafetyRank(m.SafetyTier) >= requiredSafety || !domain.RuleEnabled(cfg, "R-SAFE-01") {
			detail := "普通请求，不触发安全等级限制"
			if safety.Class == "sensitive" {
				detail = fmt.Sprintf("敏感请求要求 safety_tier>=%s，模型为 %s", safety.RequiredTier, m.SafetyTier)
			}
			tr.Gates = append(tr.Gates, domain.GateResult{Gate: "safety", Passed: true, Code: "safety_ok", Detail: detail})
		} else {
			g := domain.GateResult{Gate: "safety", Passed: false, Code: "safety_tier_insufficient", RuleID: "R-SAFE-01",
				Detail: fmt.Sprintf("命中敏感关键词 %v；模型 %s 的 safety_tier=%s 低于要求 %s", safety.MatchedKeywords, m.ID, m.SafetyTier, safety.RequiredTier)}
			tr.Gates = append(tr.Gates, g)
			st.blocks = append(st.blocks, g)
			if tr.Outcome == domain.CandNotReached {
				tr.Outcome = domain.CandSkippedSafety
				tr.ReasonCode = domain.ReasonSafetyReroute
				tr.Reason = g.Detail
			}
		}

		// 4) 预算闸门（请求预算与租户当日剩余双重约束）。
		if !domain.RuleEnabled(cfg, "R-BUDGET-01") {
			tr.Gates = append(tr.Gates, domain.GateResult{Gate: "budget", Passed: true, Code: "budget_rule_disabled", Detail: "预算规则在配置中停用"})
		} else if estCost > requestMax+1e-9 {
			g := domain.GateResult{Gate: "budget", Passed: false, Code: "over_request_budget", RuleID: "R-BUDGET-01",
				Detail: fmt.Sprintf("预估费用 $%.6f 超过本次请求预算 $%.6f（输入 %d / 输出 %d tokens，单价 入$%.2f 出$%.2f 每百万）",
					estCost, requestMax, est.InputTokens, est.OutputTokens, m.Price.InputPer1M, m.Price.OutputPer1M)}
			tr.Gates = append(tr.Gates, g)
			st.blocks = append(st.blocks, g)
			if tr.Outcome == domain.CandNotReached {
				tr.Outcome = domain.CandSkippedBudget
				tr.ReasonCode = domain.ReasonBudgetDegradation
				tr.Reason = g.Detail
			}
		} else if estCost > remainingTenant+1e-9 {
			g := domain.GateResult{Gate: "budget", Passed: false, Code: "over_tenant_remaining", RuleID: "R-BUDGET-01",
				Detail: fmt.Sprintf("预估费用 $%.6f 超过租户当日剩余预算 $%.6f（日上限 $%.2f，已用 $%.6f）",
					estCost, remainingTenant, cfg.Budget.TenantDailyMaxUSD, rec.Budget.TenantSpentBeforeUSD)}
			tr.Gates = append(tr.Gates, g)
			st.blocks = append(st.blocks, g)
			if tr.Outcome == domain.CandNotReached {
				tr.Outcome = domain.CandSkippedBudget
				tr.ReasonCode = domain.ReasonBudgetExhausted
				tr.Reason = g.Detail
			}
		} else {
			tr.Gates = append(tr.Gates, domain.GateResult{Gate: "budget", Passed: true, Code: "budget_ok",
				Detail: fmt.Sprintf("预估 $%.6f <= 请求预算 $%.6f 且 <= 租户剩余 $%.6f", estCost, requestMax, remainingTenant)})
		}

		st.tr = tr
		states = append(states, st)
	}
	return states
}

// emitGateRules 把每个未通过闸门转成一条可回读的触发规则记录。
func (e *Engine) emitGateRules(cfg domain.Config, states []*traceState, now time.Time, rec *domain.RouteRecord) {
	for _, st := range states {
		for _, g := range st.blocks {
			if g.RuleID == "" {
				continue
			}
			ruleName := g.Gate
			if r, ok := domain.FindRule(cfg, g.RuleID); ok {
				ruleName = r.Name
			}
			kind := domain.RuleKindBoundary
			if g.Gate == "budget" {
				kind = domain.RuleKindBudget
			}
			rec.TriggeredRules = append(rec.TriggeredRules, domain.TriggeredRule{
				RuleID:       g.RuleID,
				RuleName:     ruleName,
				Kind:         kind,
				FromModel:    st.model.ID,
				ReasonCode:   g.Code,
				ActualReason: g.Detail,
				Detail:       fmt.Sprintf("候选 %s（%s）在 %s 闸门被拦截", st.model.ID, st.model.Name, g.Gate),
				At:           now.Format(time.RFC3339),
			})
		}
	}
}

// denyForced 处理强制模型越过硬边界：记录 403 决策与可替代候选，不发起任何 mock 调用。
func (e *Engine) denyForced(rec *domain.RouteRecord, cfg domain.Config, st *traceState, hard *domain.GateResult, states []*traceState, now time.Time, started time.Time) {
	ruleName := hard.Gate
	if r, ok := domain.FindRule(cfg, hard.RuleID); ok {
		ruleName = r.Name
	}
	alternatives := []string{}
	for _, cand := range states {
		blocked := false
		for _, g := range cand.blocks {
			if g.Gate == "role" || g.Gate == "safety" || g.Gate == "enabled" {
				blocked = true
				break
			}
		}
		if !blocked && cand.model.ID != st.model.ID {
			alternatives = append(alternatives, cand.model.ID)
		}
	}
	message := fmt.Sprintf("请求强制指定模型 %s，但它未通过 %s 边界：%s。用户可以查看全部候选模型，但无权强制越过安全或权限边界；服务端已拒绝该请求且未调用该模型。",
		st.model.ID, ruleName, hard.Detail)
	rec.Status = domain.StatusDenied
	rec.HTTPStatus = 403
	rec.ReasonCode = domain.ReasonBoundaryDenied
	rec.RoutingReason = message
	rec.Boundary = &domain.BoundaryDenial{
		RuleID:       hard.RuleID,
		RuleName:     ruleName,
		TargetModel:  st.model.ID,
		ReasonCode:   hard.Code,
		Message:      hard.Detail,
		Alternatives: alternatives,
	}
	rec.EligibleAlternatives = alternatives
	rec.DurationMS = time.Since(started).Milliseconds()
	rec.Candidates = tracesToValues(states)
}

func tracesToValues(states []*traceState) []domain.CandidateTrace {
	out := make([]domain.CandidateTrace, 0, len(states))
	for _, st := range states {
		out = append(out, st.tr)
	}
	return out
}
