package engine

import (
	"fmt"
	"time"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/store"
)

type ApprovalService struct {
	Store   *store.Store
	Catalog domain.Catalog
	Now     Clock
}

func NewApprovalService(st *store.Store, catalog domain.Catalog, now Clock) *ApprovalService {
	if now == nil {
		now = time.Now
	}
	return &ApprovalService{Store: st, Catalog: catalog, Now: now}
}

func (s *ApprovalService) checkDrift(result domain.SimulationResult, account domain.AccountState, now time.Time) error {
	if account.PlanID != result.CurrentPlanID {
		return fmt.Errorf("生产套餐已从 %s 变为 %s，模拟基线失效", result.CurrentPlanID, account.PlanID)
	}
	if account.Status != result.AccountStatus {
		return fmt.Errorf("账户状态已从 %s 变为 %s，模拟基线失效", result.AccountStatus, account.Status)
	}
	current := account.EffectiveEntitlements(now)
	if !sameEntitlements(current, result.Current) {
		return fmt.Errorf("生产有效权益已漂移（临时授权可能已到期或新增），请重新模拟")
	}
	return nil
}

func (s *ApprovalService) Approve(simulationID string) (domain.ChangeRecord, error) {
	now := s.Now()
	result, err := s.Store.LoadSimulation(simulationID)
	if err != nil {
		return domain.ChangeRecord{}, fmt.Errorf("加载模拟结果失败: %w", err)
	}
	if result.Status != domain.SimSimulated {
		return domain.ChangeRecord{}, fmt.Errorf("模拟结果当前状态为 %s，仅 simulated 状态可审批", result.Status)
	}
	account, err := s.Store.LoadAccount(result.AccountID)
	if err != nil {
		return domain.ChangeRecord{}, fmt.Errorf("加载账户失败: %w", err)
	}
	if err := s.checkDrift(result, account, now); err != nil {
		return domain.ChangeRecord{}, err
	}

	before := account.EffectiveEntitlements(now)
	change := domain.ChangeRecord{
		ID:           store.NewID("chg"),
		SimulationID: result.ID,
		AccountID:    account.AccountID,
		Operation:    result.Operation,
		ApprovedAt:   now,
		PlanBefore:   account.PlanID,
		PlanAfter:    account.PlanID,
		StatusBefore: account.Status,
		StatusAfter:  account.Status,
		Before:       before,
	}

	switch result.Operation {
	case domain.OpUpgrade, domain.OpDowngrade:
		targetPlan, planErr := s.Catalog.Plan(result.TargetPlanID)
		if planErr != nil {
			return domain.ChangeRecord{}, planErr
		}
		account.PlanID = targetPlan.ID
		account.Status = domain.AccountActive
		account.Base = targetPlan.Entitlements()
		change.PlanAfter = targetPlan.ID
		change.StatusAfter = domain.AccountActive
	case domain.OpDeactivate:
		account.Status = domain.AccountDeactivated
		change.StatusAfter = domain.AccountDeactivated
	case domain.OpTempAuth:
		if result.Grant == nil {
			return domain.ChangeRecord{}, fmt.Errorf("模拟结果缺少临时授权内容")
		}
		grant := domain.TempGrant{
			ID:            store.NewID("grant"),
			ChangeID:      change.ID,
			Reason:        result.Grant.Reason,
			Models:        append([]string(nil), result.Grant.Models...),
			Tools:         append([]string(nil), result.Grant.Tools...),
			ContextWindow: result.Grant.ContextWindow,
			Concurrency:   result.Grant.Concurrency,
			ValidFrom:     result.Grant.ValidFrom,
			ExpiresAt:     result.Grant.ExpiresAt,
		}
		account.Grants = append(account.Grants, grant)
		change.Grant = &grant
	}

	account.Version++
	account.UpdatedAt = now
	change.After = account.EffectiveEntitlements(now)

	if err := s.Store.SaveAccount(account); err != nil {
		return domain.ChangeRecord{}, err
	}
	if err := s.Store.SaveChange(change); err != nil {
		return domain.ChangeRecord{}, err
	}
	result.Status = domain.SimApproved
	result.ApprovedAt = &now
	result.ChangeID = change.ID
	if err := s.Store.SaveSimulation(result); err != nil {
		return domain.ChangeRecord{}, err
	}
	return change, nil
}

func (s *ApprovalService) Reject(simulationID, reason string) error {
	now := s.Now()
	result, err := s.Store.LoadSimulation(simulationID)
	if err != nil {
		return fmt.Errorf("加载模拟结果失败: %w", err)
	}
	if result.Status != domain.SimSimulated {
		return fmt.Errorf("模拟结果当前状态为 %s，仅 simulated 状态可拒绝", result.Status)
	}
	result.Status = domain.SimRejected
	result.RejectedAt = &now
	if reason != "" {
		result.Warnings = append(result.Warnings, "审批拒绝原因: "+reason)
	}
	return s.Store.SaveSimulation(result)
}

func sameEntitlements(a, b domain.Entitlements) bool {
	if a.ContextWindow != b.ContextWindow || a.Concurrency != b.Concurrency {
		return false
	}
	if len(a.Models) != len(b.Models) || len(a.Tools) != len(b.Tools) {
		return false
	}
	for _, item := range a.Models {
		if !contains(b.Models, item) {
			return false
		}
	}
	for _, item := range a.Tools {
		if !contains(b.Tools, item) {
			return false
		}
	}
	return true
}
