// Package remediate implements the safe half of drift repair: restoring
// auto-fixable numeric guardrail fields to their approved baseline values
// and assembling the approval queue for every drift that cannot be
// auto-fixed. Baselines are never touched here.
package remediate

import (
	"fmt"
	"time"

	"github.com/lsafjasf/driftguard/internal/mock"
	"github.com/lsafjasf/driftguard/internal/model"
)

// PlanAutoFixes returns the planned automatic actions without mutating the
// actual config (used by `fix --dry-run`).
func PlanAutoFixes(drifts []model.Drift, now time.Time) []model.AppliedFix {
	var applied []model.AppliedFix
	for _, d := range drifts {
		if !d.AutoFixable {
			continue
		}
		applied = append(applied, model.AppliedFix{
			DriftID: d.ID, Dimension: d.Dimension, EntityID: d.EntityID, Field: d.Field,
			From: d.Actual, To: d.Baseline, Action: d.FixAction, AppliedAt: now.Format(time.RFC3339),
		})
	}
	return applied
}

// ApplyAutoFixes restores every auto-fixable field on the actual state to
// the baseline value and appends audit events to the edit log. It returns
// the applied actions. The caller must validate the resulting config and
// persist the state.
func ApplyAutoFixes(state *model.ActualState, drifts []model.Drift, now time.Time) ([]model.AppliedFix, error) {
	planned := PlanAutoFixes(drifts, now)
	for _, fix := range planned {
		if err := restoreField(&state.Config, fix); err != nil {
			return nil, err
		}
		state.EditLog = append(state.EditLog, model.EditEvent{
			ID:        fmt.Sprintf("FIX-%d-%s", now.UnixNano(), fix.DriftID[len(fix.DriftID)-6:]),
			At:        fix.AppliedAt,
			Actor:     "driftguard-auto-fix",
			Source:    "auto-remediation",
			Dimension: fix.Dimension,
			EntityID:  fix.EntityID,
			Field:     fix.Field,
			Note:      fmt.Sprintf("自动恢复基线值：%v → %v（基线保持不变）", fix.From, fix.To),
		})
	}
	state.UpdatedAt = now.Format(time.RFC3339)
	return planned, nil
}

func restoreField(cfg *model.Config, fix model.AppliedFix) error {
	baselineValue, ok := fix.To.(int)
	if !ok {
		return fmt.Errorf("自动修复仅支持整型护栏字段，%s/%s 的基线值类型为 %T", fix.Dimension, fix.Field, fix.To)
	}
	switch fix.Dimension {
	case model.DimensionRoute:
		for i := range cfg.Routes {
			if cfg.Routes[i].ID != fix.EntityID {
				continue
			}
			switch fix.Field {
			case "timeoutMs":
				cfg.Routes[i].TimeoutMS = baselineValue
			case "rateLimitRpm":
				cfg.Routes[i].RateLimitRPM = baselineValue
			default:
				return fmt.Errorf("路由字段 %s 不在自动恢复白名单", fix.Field)
			}
			return nil
		}
	case model.DimensionModel:
		for i := range cfg.Models {
			if cfg.Models[i].ID != fix.EntityID {
				continue
			}
			if fix.Field != "maxTokens" {
				return fmt.Errorf("模型字段 %s 不在自动恢复白名单", fix.Field)
			}
			cfg.Models[i].MaxTokens = baselineValue
			return nil
		}
	}
	return fmt.Errorf("未找到待修复实体 %s/%s", fix.Dimension, fix.EntityID)
}

// BuildApprovalQueue creates the JSON queue document for all non-auto drifts,
// enriched with the local-mock impact summary.
func BuildApprovalQueue(tenant string, drifts []model.Drift, preview *mock.PreviewResult, now time.Time) *model.ApprovalQueue {
	queue := &model.ApprovalQueue{
		TenantID:    tenant,
		QueueID:     "APQ-" + now.Format("20060102-150405"),
		Status:      "pending",
		GeneratedAt: now.Format(time.RFC3339),
		UpdatedAt:   now.Format(time.RFC3339),
		Items:       []model.ApprovalItem{},
	}
	impactByDrift := map[string]mock.DriftImpact{}
	if preview != nil {
		for _, di := range preview.DriftImpacts {
			impactByDrift[di.DriftID] = di
		}
	}
	for _, d := range drifts {
		if d.AutoFixable {
			continue
		}
		item := model.ApprovalItem{
			ApprovalID:      "APV-" + d.ID[4:],
			DriftID:         d.ID,
			TenantID:        tenant,
			Dimension:       d.Dimension,
			DimensionCN:     d.DimensionCN,
			EntityID:        d.EntityID,
			EntityName:      d.EntityName,
			Field:           d.Field,
			Path:            d.Path,
			Kind:            string(d.Kind),
			Severity:        d.Severity,
			BaselineValue:   d.Baseline,
			ActualValue:     d.Actual,
			Actor:           d.Actor,
			EditAt:          d.EditAt,
			Reason:          d.Policy,
			SuggestedAction: suggestedAction(d),
			Status:          "pending",
			CreatedAt:       now.Format(time.RFC3339),
		}
		if di, ok := impactByDrift[d.ID]; ok {
			item.ImpactSummary = fmt.Sprintf("本地 mock 预览命中 %d 个样例请求：%s", di.AffectedCount, joinIDs(di.AffectedRequestIDs))
		}
		queue.Items = append(queue.Items, item)
	}
	queue.Count = len(queue.Items)
	return queue
}

func suggestedAction(d model.Drift) string {
	switch d.Dimension {
	case model.DimensionRoute:
		if d.Kind == model.ChangeAdded {
			return "确认新路由是否为合法业务变更：批准后通过 baseline approve 生成新版本基线；否则移除该路由"
		}
		return "审核路由变更与流量影响；批准后将新路由值纳入下一版不可覆盖基线，驳回则恢复基线值"
	case model.DimensionPrompt:
		return "人工审核提示词内容与注入/外发风险标记；确认安全后批准并发布为新基线版本"
	case model.DimensionModel:
		if d.Kind == model.ChangeAdded {
			return "审核未登记模型的提供方、成本与能力；批准后纳入模型基线，否则停用/移除"
		}
		return "审核模型参数变更；批准后更新基线版本，驳回则恢复基线值"
	case model.DimensionTool:
		return "安全审批工具授权与范围（最小权限）；批准后更新工具权限基线，驳回则恢复拒绝/原范围"
	}
	return "人工审批该差异后再决定纳入新基线或回退"
}

func joinIDs(ids []string) string {
	if len(ids) == 0 {
		return "无"
	}
	out := ""
	for i, id := range ids {
		if i > 4 {
			out += fmt.Sprintf(" 等 %d 个", len(ids))
			break
		}
		if i > 0 {
			out += ", "
		}
		out += id
	}
	return out
}
