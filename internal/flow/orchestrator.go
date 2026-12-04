// Package flow 编排租户停用流程：
// 冻结租户 → 撤销模型权限 → 停用 API Key → 停止任务队列
// → 分段导出 → 分段删除 → 安排数据清除 → 标记完成。
// 任一阶段失败都会使租户保持 frozen 并记录失败原因，绝不标记完成。
package flow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/mock"
	"tenantdeactivate/internal/segjob"
	"tenantdeactivate/internal/state"
)

// 阶段名（同时作为 JSON 中 stages 的键与审计 stage）。
const (
	StageFreeze        = "freeze"
	StageRevokeModels  = "revoke_model_permissions"
	StageDisableKeys   = "disable_api_keys"
	StageStopQueues    = "stop_task_queues"
	StageExport        = "export_data"
	StageDelete        = "delete_data"
	StageSchedulePurge = "schedule_data_purge"
)

// StageOrder 是规定的执行顺序。
var StageOrder = []string{
	StageFreeze, StageRevokeModels, StageDisableKeys, StageStopQueues,
	StageExport, StageDelete, StageSchedulePurge,
}

// ErrStageFault 标记编排器注入的阶段级模拟故障。
var ErrStageFault = errors.New("阶段注入故障")

// MockService 抽象本地 mock 控制面（*client.Client 满足该接口）。
type MockService interface {
	ListAPIKeys(ctx context.Context, tenantID string) ([]mock.APIKey, error)
	DisableAPIKey(ctx context.Context, id string) (*mock.APIKey, error)
	ListModelPermissions(ctx context.Context, tenantID string) ([]mock.ModelPermission, error)
	RevokeModelPermission(ctx context.Context, id string) (*mock.ModelPermission, error)
	ListQueues(ctx context.Context, tenantID string) ([]mock.TaskQueue, error)
	StopQueue(ctx context.Context, id string) (*mock.TaskQueue, error)
}

// Config 是编排器配置。
type Config struct {
	Store       *state.Store
	TenantID    string
	Mock        MockService
	MockBaseURL string
	Faults      state.FaultPlan
	Audit       *audit.Logger
	SegmentSize int
	PurgeDelay  time.Duration
	Now         func() time.Time
	Logf        func(format string, args ...any)
}

// Orchestrator 执行一次可恢复的租户停用流程。
type Orchestrator struct {
	cfg   Config
	now   func() time.Time
	logf  func(string, ...any)
	audit *audit.Logger
	rec   *state.TenantRecord
}

// New 创建编排器并填充默认值。
func New(cfg Config) *Orchestrator {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.Audit == nil {
		cfg.Audit = audit.New(cfg.Store)
	}
	if cfg.SegmentSize <= 0 {
		cfg.SegmentSize = 5
	}
	return &Orchestrator{cfg: cfg, now: cfg.Now, logf: cfg.Logf, audit: cfg.Audit}
}

// Record 返回当前租户记录（Run 之后有效）。
func (o *Orchestrator) Record() *state.TenantRecord { return o.rec }

// Run 执行（或从检查点恢复）整个停用流程。成功时租户状态为 deactivated；
// 任何阶段失败都返回错误且租户保持 frozen，失败原因已写入 JSON。
func (o *Orchestrator) Run(ctx context.Context) (*state.TenantRecord, error) {
	if o.cfg.Store == nil {
		return nil, errors.New("缺少状态存储 Store")
	}
	if o.cfg.Mock == nil {
		return nil, errors.New("缺少本地 mock 客户端")
	}
	tenantID := o.cfg.TenantID

	lock, err := o.cfg.Store.LockTenant(tenantID)
	if err != nil {
		return nil, err
	}
	defer lock.Unlock()

	var rec state.TenantRecord
	if err := state.LoadJSON(o.cfg.Store.TenantPath(tenantID), &rec); err != nil {
		return nil, fmt.Errorf("加载租户记录 %s: %w（请先运行 init）", o.cfg.Store.TenantPath(tenantID), err)
	}
	o.rec = &rec

	if o.rec.Status == state.TenantDeactivated {
		o.logf("租户 %s 已处于 deactivated 完成状态，无需重复执行", tenantID)
		return o.rec, nil
	}

	if o.rec.Deactivation == nil {
		o.rec.Deactivation = &state.Deactivation{
			StartedAt: o.now().UTC(),
			Stages:    make(map[string]*state.StageState),
			Failures:  []state.Failure{},
		}
	}
	if o.rec.Deactivation.Failures == nil {
		o.rec.Deactivation.Failures = []state.Failure{}
	}
	o.rec.Deactivation.MockBaseURL = o.cfg.MockBaseURL

	// 第一步即冻结并立即落盘：停用未完成前，租户始终保持 frozen。
	firstFreeze := o.rec.FrozenAt == nil
	o.freezeTenant()
	if err := o.save(); err != nil {
		return o.rec, err
	}
	if firstFreeze {
		if err := o.audit.Record(tenantID, StageFreeze, StageFreeze, state.AuditSuccess, "tenant_status=frozen"); err != nil {
			return o.rec, err
		}
	}
	if st := o.rec.Deactivation.Stages[StageFreeze]; st == nil || st.Status != state.StageDone {
		o.rec.Deactivation.Stages[StageFreeze] = &state.StageState{
			Name: StageFreeze, Status: state.StageDone, Count: 1,
			Summary: "租户已冻结，停用完成前拒绝变更", UpdatedAt: o.now().UTC(),
		}
		if err := o.save(); err != nil {
			return o.rec, err
		}
	}

	stageFuncs := map[string]func(context.Context) (int, string, error){
		StageRevokeModels:  o.runRevokeModels,
		StageDisableKeys:   o.runDisableKeys,
		StageStopQueues:    o.runStopQueues,
		StageExport:        o.runExport,
		StageDelete:        o.runDelete,
		StageSchedulePurge: o.runSchedulePurge,
	}

	for _, name := range StageOrder[1:] {
		if err := ctx.Err(); err != nil {
			return o.rec, err
		}
		if err := o.runStage(ctx, name, stageFuncs[name]); err != nil {
			return o.rec, err
		}
	}

	completedAt := o.now().UTC()
	o.rec.Deactivation.CompletedAt = &completedAt
	o.rec.Deactivation.CurrentStage = ""
	o.rec.Status = state.TenantDeactivated
	o.rec.UpdatedAt = completedAt
	if err := o.save(); err != nil {
		return o.rec, err
	}
	if err := o.audit.Record(tenantID, "tenant_deactivated", "", state.AuditSuccess,
		fmt.Sprintf("stages=%d all_succeeded=true", len(o.rec.Deactivation.Stages))); err != nil {
		return o.rec, err
	}
	o.logf("租户 %s 停用流程全部成功，已标记为 deactivated", tenantID)
	return o.rec, nil
}

// runStage 执行单个阶段：处理幂等跳过、阶段级故障注入、失败持久化与审计。
func (o *Orchestrator) runStage(ctx context.Context, name string, fn func(context.Context) (int, string, error)) error {
	d := o.rec.Deactivation
	st := d.Stages[name]
	if st == nil {
		st = &state.StageState{Name: name}
		d.Stages[name] = st
	}
	if st.Status == state.StageDone {
		o.logf("阶段 [%s] 已完成，跳过（%s）", name, st.Summary)
		return nil
	}

	st.Attempts++
	st.Status = state.StageRunning
	st.Error = ""
	st.UpdatedAt = o.now().UTC()
	d.CurrentStage = name
	o.rec.UpdatedAt = o.now().UTC()
	if err := o.save(); err != nil {
		return err
	}

	if rule, hit := o.cfg.Faults.StageFault(name, st.Attempts); hit {
		msg := fmt.Sprintf("阶段 %s 第 %d 次尝试触发注入故障（该规则前 %d 次失败）",
			name, st.Attempts, rule.FailTimes)
		return o.failStage(name, st, fmt.Errorf("%w: %s", ErrStageFault, msg))
	}

	count, summary, err := fn(ctx)
	if err != nil {
		return o.failStage(name, st, err)
	}

	st.Status = state.StageDone
	st.Count = count
	st.Summary = summary
	st.Error = ""
	st.UpdatedAt = o.now().UTC()
	d.CurrentStage = ""
	o.rec.UpdatedAt = st.UpdatedAt
	if err := o.save(); err != nil {
		return err
	}
	if err := o.audit.Record(o.cfg.TenantID, name, name, state.AuditSuccess, summary); err != nil {
		return err
	}
	o.logf("[完成] %s — %s", name, summary)
	return nil
}

// failStage 记录失败原因并确保租户保持冻结；任何失败都不会走向完成。
func (o *Orchestrator) failStage(name string, st *state.StageState, err error) error {
	now := o.now().UTC()
	msg := err.Error()
	st.Status = state.StageFailed
	st.Error = msg
	st.UpdatedAt = now

	failure := state.Failure{Stage: name, Attempt: st.Attempts, Error: msg, At: now}
	var segmentErr *segjob.SegmentError
	if errors.As(err, &segmentErr) {
		failure.Segment = segmentErr.Index
	}
	d := o.rec.Deactivation
	d.Failures = append(d.Failures, failure)
	d.LastError = &failure
	d.CurrentStage = name
	o.rec.Status = state.TenantFrozen
	o.rec.UpdatedAt = now
	if saveErr := o.save(); saveErr != nil {
		o.logf("警告：失败状态落盘失败: %v", saveErr)
	}
	if auditErr := o.audit.Record(o.cfg.TenantID, name, name, state.AuditFailure, truncateDetail(msg)); auditErr != nil {
		o.logf("警告：失败审计写入失败: %v", auditErr)
	}
	o.logf("[失败] %s — %s", name, msg)
	return fmt.Errorf("阶段 %s 未成功，租户保持 frozen: %w", name, err)
}

func (o *Orchestrator) freezeTenant() {
	now := o.now().UTC()
	o.rec.Status = state.TenantFrozen
	o.rec.UpdatedAt = now
	if o.rec.FrozenAt == nil {
		o.rec.FrozenAt = &now
	}
}

func (o *Orchestrator) save() error {
	return state.SaveJSON(o.cfg.Store.TenantPath(o.cfg.TenantID), o.rec)
}

func truncateDetail(s string) string {
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}

// mockBaseURL 尽量从客户端类型中提取 BaseURL 用于记录；无法提取时留空。
