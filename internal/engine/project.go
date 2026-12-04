package engine

import (
	"fmt"
	"time"

	"entitlementsim/internal/domain"
)

func (e *Engine) projectPlanChange(req Request, account domain.AccountState, current domain.Entitlements, now time.Time, result *domain.SimulationResult) {
	targetPlan, _ := e.Catalog.Plan(req.TargetPlan)
	projectedBase := targetPlan.Entitlements()

	projected := projectedBase
	for _, grant := range account.ActiveGrants(now) {
		projected.Models = mergeUnique(projected.Models, grant.Models)
		projected.Tools = mergeUnique(projected.Tools, grant.Tools)
		if grant.ContextWindow > projected.ContextWindow {
			projected.ContextWindow = grant.ContextWindow
		}
		if grant.Concurrency > projected.Concurrency {
			projected.Concurrency = grant.Concurrency
		}
	}

	result.ProjectedStatus = domain.AccountActive
	result.Projected = projected
	result.Diff = e.buildDiff(current, projected)
	if len(account.ActiveGrants(now)) > 0 {
		result.Warnings = append(result.Warnings, "当前生效中的临时授权会叠加到新套餐，到期后自动失效")
	}
}

func (e *Engine) projectDeactivate(account domain.AccountState, current domain.Entitlements, result *domain.SimulationResult) {
	zero := domain.Entitlements{Models: []string{}, Tools: []string{}}
	result.ProjectedStatus = domain.AccountDeactivated
	result.Projected = zero
	result.Diff = e.buildDiff(current, zero)
	result.Warnings = append(result.Warnings, "停用后新请求将被拒绝，临时授权立即不再生效")
}

func (e *Engine) projectTempAuth(req Request, account domain.AccountState, current domain.Entitlements, now time.Time, result *domain.SimulationResult) error {
	spec := req.Grant
	for _, modelID := range spec.Models {
		if _, err := e.Catalog.Model(modelID); err != nil {
			return fmt.Errorf("临时授权模型无效: %w", err)
		}
	}
	validFrom := now
	expiresAt := now.Add(spec.TTL)
	result.Grant = &domain.GrantPreview{
		Models:        append([]string(nil), spec.Models...),
		Tools:         append([]string(nil), spec.Tools...),
		ContextWindow: spec.ContextWindow,
		Concurrency:   spec.Concurrency,
		Reason:        spec.Reason,
		ValidFrom:     validFrom,
		ExpiresAt:     expiresAt,
	}
	projected := domain.CloneEntitlements(current)
	projected.Models = mergeUnique(projected.Models, spec.Models)
	projected.Tools = mergeUnique(projected.Tools, spec.Tools)
	if spec.ContextWindow > projected.ContextWindow {
		projected.ContextWindow = spec.ContextWindow
	}
	if spec.Concurrency > projected.Concurrency {
		projected.Concurrency = spec.Concurrency
	}
	result.ProjectedStatus = domain.AccountActive
	result.Projected = projected
	result.Diff = e.buildDiff(current, projected)
	result.Warnings = append(result.Warnings, fmt.Sprintf("临时授权将于 %s 到期，到期后自动恢复基础权益", expiresAt.Format(time.RFC3339)))
	return nil
}

func (e *Engine) buildDiff(before, after domain.Entitlements) domain.DimensionDiff {
	diff := domain.DimensionDiff{
		ModelsAdded:       []domain.ModelInfo{},
		ModelsRemoved:     []domain.ModelInfo{},
		ToolsAdded:        []string{},
		ToolsRemoved:      []string{},
		ContextBefore:     before.ContextWindow,
		ContextAfter:      after.ContextWindow,
		ConcurrencyBefore: before.Concurrency,
		ConcurrencyAfter:  after.Concurrency,
	}
	for _, modelID := range after.Models {
		if !contains(before.Models, modelID) {
			if model, err := e.Catalog.Model(modelID); err == nil {
				diff.ModelsAdded = append(diff.ModelsAdded, model)
			}
		}
	}
	for _, modelID := range before.Models {
		if !contains(after.Models, modelID) {
			if model, err := e.Catalog.Model(modelID); err == nil {
				diff.ModelsRemoved = append(diff.ModelsRemoved, model)
			}
		}
	}
	for _, toolID := range after.Tools {
		if !contains(before.Tools, toolID) {
			diff.ToolsAdded = append(diff.ToolsAdded, toolID)
		}
	}
	for _, toolID := range before.Tools {
		if !contains(after.Tools, toolID) {
			diff.ToolsRemoved = append(diff.ToolsRemoved, toolID)
		}
	}
	return diff
}

func mergeUnique(lists ...[]string) []string {
	seen := map[string]bool{}
	merged := []string{}
	for _, list := range lists {
		for _, item := range list {
			if !seen[item] {
				seen[item] = true
				merged = append(merged, item)
			}
		}
	}
	return merged
}

func contains(list []string, item string) bool {
	for _, entry := range list {
		if entry == item {
			return true
		}
	}
	return false
}
