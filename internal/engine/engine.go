package engine

import (
	"fmt"
	"time"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/store"
)

type Clock func() time.Time

type Engine struct {
	Store   *store.Store
	Catalog domain.Catalog
	Now     Clock
}

func New(st *store.Store, catalog domain.Catalog, now Clock) *Engine {
	if now == nil {
		now = time.Now
	}
	return &Engine{Store: st, Catalog: catalog, Now: now}
}

func (e *Engine) StoreRoot() string { return e.Store.Root() }

func (e *Engine) LoadResult(id string) (domain.SimulationResult, error) {
	return e.Store.LoadSimulation(id)
}

type Request struct {
	AccountID  string
	Operation  domain.Operation
	TargetPlan string
	Grant      *domain.GrantSpec
	Reason     string
}

func (e *Engine) Simulate(req Request) (domain.SimulationResult, error) {
	now := e.Now()
	account, err := e.Store.LoadAccount(req.AccountID)
	if err != nil {
		return domain.SimulationResult{}, fmt.Errorf("加载账户失败: %w", err)
	}
	if err := e.validate(req, account); err != nil {
		return domain.SimulationResult{}, err
	}

	current := account.EffectiveEntitlements(now)
	warnings := []string{}
	if account.Status == domain.AccountDeactivated {
		warnings = append(warnings, "账户当前处于停用状态，有效权益已清零")
	}
	if len(account.Grants) > 0 {
		active := len(account.ActiveGrants(now))
		expired := len(account.Grants) - active
		if expired > 0 {
			warnings = append(warnings, fmt.Sprintf("存在 %d 个已过期临时授权，不参与有效权益计算", expired))
		}
	}

	result := domain.SimulationResult{
		ID:                store.NewID("sim"),
		AccountID:         req.AccountID,
		Operation:         req.Operation,
		TargetPlanID:      req.TargetPlan,
		Reason:            req.Reason,
		CreatedAt:         now,
		Status:            domain.SimSimulated,
		ProductionTouched: false,
		CurrentPlanID:     account.PlanID,
		AccountStatus:     account.Status,
		Current:           current,
		Warnings:          warnings,
		TaskImpacts:       []domain.TaskImpact{},
	}

	switch req.Operation {
	case domain.OpUpgrade, domain.OpDowngrade:
		e.projectPlanChange(req, account, current, now, &result)
	case domain.OpDeactivate:
		e.projectDeactivate(account, current, &result)
	case domain.OpTempAuth:
		if err := e.projectTempAuth(req, account, current, now, &result); err != nil {
			return domain.SimulationResult{}, err
		}
	default:
		return domain.SimulationResult{}, fmt.Errorf("不支持的操作类型: %s", req.Operation)
	}

	if err := e.attachTaskImpacts(req, now, &result); err != nil {
		return domain.SimulationResult{}, err
	}
	if err := e.Store.SaveSimulation(result); err != nil {
		return domain.SimulationResult{}, err
	}
	return result, nil
}

func (e *Engine) validate(req Request, account domain.AccountState) error {
	switch req.Operation {
	case domain.OpUpgrade, domain.OpDowngrade:
		target, err := e.Catalog.Plan(req.TargetPlan)
		if err != nil {
			return err
		}
		current, err := e.Catalog.Plan(account.PlanID)
		if err != nil {
			return fmt.Errorf("当前套餐无效: %s", account.PlanID)
		}
		if target.ID == current.ID {
			return fmt.Errorf("目标套餐与当前套餐相同: %s", target.ID)
		}
		if req.Operation == domain.OpUpgrade && target.Rank <= current.Rank {
			return fmt.Errorf("%s 等级不高于当前套餐 %s，不能按升级处理", target.Name, current.Name)
		}
		if req.Operation == domain.OpDowngrade && target.Rank >= current.Rank {
			return fmt.Errorf("%s 等级不低于当前套餐 %s，不能按降级处理", target.Name, current.Name)
		}
	case domain.OpDeactivate:
		if account.Status == domain.AccountDeactivated {
			return fmt.Errorf("账户已经是停用状态")
		}
	case domain.OpTempAuth:
		if req.Grant == nil {
			return fmt.Errorf("临时授权必须提供授权内容")
		}
		if req.Grant.TTL <= 0 {
			return fmt.Errorf("临时授权时长必须大于 0")
		}
		if account.Status == domain.AccountDeactivated {
			return fmt.Errorf("停用账户不能授予临时授权，请先恢复套餐")
		}
	default:
		return fmt.Errorf("不支持的操作类型: %s", req.Operation)
	}
	return nil
}
