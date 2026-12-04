// Package router 实现模型选择的确定性决策引擎：
// 权限/安全/预算硬闸门 → 候选排序 → 本地 mock 调用 → 故障降级 → 透明记录。
// 引擎不依赖任何第三方库，所有边界在 Go 代码内强制执行。
package router

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"modelpanel/internal/domain"
	"modelpanel/internal/mockllm"
)

// Engine 是无状态（除互斥锁外）的路由引擎；mock 客户端可替换以便测试。
type Engine struct {
	mu   sync.Mutex
	mock *mockllm.Client
}

// New 创建使用本地 mock 客户端的引擎。
func New() *Engine {
	return &Engine{mock: mockllm.New()}
}

// NewWithMock 允许注入自定义 mock 客户端（测试用）。
func NewWithMock(c *mockllm.Client) *Engine {
	return &Engine{mock: c}
}

// Input 是一次路由决策的输入。
type Input struct {
	Request           domain.ChatRequest
	Config            domain.Config
	ConfigChecksum    string
	TenantSpentBefore float64
	RecordID          string
}

// traceState 是评估阶段的可变候选轨迹（指针，决策阶段补全结果）。
type traceState struct {
	tr     domain.CandidateTrace
	model  domain.Model
	blocks []domain.GateResult // 未通过的闸门
}

// Route 执行完整路由并返回可持久化的透明记录。
// 调用方负责预算台账的读取与成功后的结算；Engine 内部串行化单次决策。
func (e *Engine) Route(in Input) *domain.RouteRecord {
	e.mu.Lock()
	defer e.mu.Unlock()

	started := time.Now()
	req := in.Request
	cfg := in.Config
	now := domain.NowShanghai()
	checksum := in.ConfigChecksum
	if checksum == "" {
		checksum = domain.Checksum(cfg)
	}
	rec := &domain.RouteRecord{
		ID:             in.RecordID,
		CreatedAt:      now.Format(time.RFC3339),
		ConfigVersion:  cfg.Version,
		ConfigRevision: cfg.Revision,
		ConfigChecksum: checksum,
		Request:        req,
		ClientRole:     req.Role,
		TriggeredRules: []domain.TriggeredRule{},
		Candidates:     []domain.CandidateTrace{},
	}
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("RR-%s-%06d", now.Format("20060102-150405"), time.Now().UnixNano()%1_000_000)
	}

	if errMsg := validateRequest(req, cfg); errMsg != "" {
		rec.Status = domain.StatusBadRequest
		rec.HTTPStatus = 400
		rec.ReasonCode = domain.ReasonBadRequest
		rec.RoutingReason = errMsg
		rec.DurationMS = time.Since(started).Milliseconds()
		return rec
	}

	requestMax := cfg.Budget.DefaultRequestMaxUSD
	if req.RequestBudgetUSD != nil {
		requestMax = *req.RequestBudgetUSD
	}
	tenantMax := cfg.Budget.TenantDailyMaxUSD
	spentBefore := domain.RoundMoney(in.TenantSpentBefore)
	remainingTenant := domain.RoundMoney(tenantMax - spentBefore)
	if remainingTenant < 0 {
		remainingTenant = 0
	}
	rec.Budget = domain.BudgetTrace{
		RequestMaxUSD:         requestMax,
		TenantDailyMaxUSD:     tenantMax,
		TenantSpentBeforeUSD:  spentBefore,
		TenantRemainingBefore: remainingTenant,
	}

	text := req.InputText()
	safety := domain.ClassifySafety(text, cfg.Safety)
	rec.Safety = safety
	roleRank := domain.RoleRank(cfg, req.Role)
	requiredSafety := domain.SafetyRank(safety.RequiredTier)

	states := e.evaluateCandidates(cfg, req, text, roleRank, safety, requiredSafety, requestMax, remainingTenant, now, rec)
	e.emitGateRules(cfg, states, now, rec)

	// 强制指定且命中权限/安全/启用硬边界：直接拒绝，不允许越过。
	if req.ForceModel != "" {
		if st := findState(states, req.ForceModel); st != nil {
			if hard := firstHardBlock(st); hard != nil {
				e.denyForced(rec, cfg, st, hard, states, now, started)
				return rec
			}
		}
	}

	e.attemptCandidates(rec, cfg, states, req, safety, now, started)
	return rec
}

func validateRequest(req domain.ChatRequest, cfg domain.Config) string {
	if _, ok := cfg.Roles[req.Role]; !ok {
		return fmt.Sprintf("请求角色 %q 不在配置角色表中（可选：%s）", req.Role, strings.Join(cfg.RoleOrder, "、"))
	}
	if strings.TrimSpace(req.Prompt) == "" && len(req.Messages) == 0 {
		return "请求内容为空：prompt 与 messages 至少需要一个非空文本"
	}
	if req.ForceModel != "" {
		if _, ok := domain.FindModel(cfg, req.ForceModel); !ok {
			return fmt.Sprintf("强制指定的模型 %q 不在候选目录中；可查看 /api/models 获取候选列表", req.ForceModel)
		}
	}
	if req.PreferModel != "" {
		if _, ok := domain.FindModel(cfg, req.PreferModel); !ok {
			return fmt.Sprintf("偏好模型 %q 不在候选目录中", req.PreferModel)
		}
	}
	if req.RequestBudgetUSD != nil && *req.RequestBudgetUSD < 0 {
		return "请求预算不能为负数"
	}
	return ""
}

// priorityOrder 返回按优先级降序、ID 升序的模型列表。
func priorityOrder(cfg domain.Config) []domain.Model {
	models := append([]domain.Model(nil), cfg.Models...)
	sort.SliceStable(models, func(i, j int) bool {
		if models[i].Priority != models[j].Priority {
			return models[i].Priority > models[j].Priority
		}
		return models[i].ID < models[j].ID
	})
	return models
}

func findState(states []*traceState, id string) *traceState {
	for _, st := range states {
		if st.model.ID == id {
			return st
		}
	}
	return nil
}

// firstHardBlock 返回权限/安全/启用类硬边界未过闸门（预算不算硬拒绝，走预算降级）。
func firstHardBlock(st *traceState) *domain.GateResult {
	for i := range st.blocks {
		g := st.blocks[i]
		if g.Gate == "role" || g.Gate == "safety" || g.Gate == "enabled" {
			return &g
		}
	}
	return nil
}
