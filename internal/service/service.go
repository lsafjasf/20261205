// Package service 把配置管理、JSON 存储、路由引擎与预算结算装配成应用服务，
// 供 HTTP API 与 CLI（demo/route）共用同一条链路。
package service

import (
	"sync"
	"time"

	"modelpanel/internal/configstore"
	"modelpanel/internal/domain"
	"modelpanel/internal/router"
	"modelpanel/internal/store"
)

// Service 是整个透明路由面板的应用入口。
type Service struct {
	cfgMgr   *configstore.Manager
	store    *store.Store
	engine   *router.Engine
	submitMu sync.Mutex
}

// New 打开数据目录与配置文件，注册热更新回调，并确保当前配置有版本记录。
func New(configPath, dataDir string) (*Service, error) {
	st, err := store.New(dataDir)
	if err != nil {
		return nil, err
	}
	mgr, err := configstore.NewManager(configPath)
	if err != nil {
		return nil, err
	}
	svc := &Service{cfgMgr: mgr, store: st, engine: router.New()}
	mgr.SetHook(svc.recordExternalChange)
	if err := svc.EnsureCurrentVersion("seed", "服务启动时载入当前配置文件并登记版本"); err != nil {
		return nil, err
	}
	return svc, nil
}

// Config 返回当前生效配置。
func (s *Service) Config() domain.Config { return s.cfgMgr.Config() }

// ConfigChecksum 返回当前配置指纹。
func (s *Service) ConfigChecksum() string { return s.cfgMgr.Checksum() }

// Store 暴露存储（API 只读端点使用）。
func (s *Service) Store() *store.Store { return s.store }

// Manager 暴露配置管理器（reload 端点使用）。
func (s *Service) Manager() *configstore.Manager { return s.cfgMgr }

// StartWatcher 启动配置文件轮询热更新。
func (s *Service) StartWatcher() { s.cfgMgr.StartWatcher() }

// Stop 停止后台监听。
func (s *Service) Stop() { s.cfgMgr.StopWatcher() }

// EnsureCurrentVersion 为当前配置补登版本日志（同指纹不重复）。
func (s *Service) EnsureCurrentVersion(source, summary string) error {
	cfg := s.cfgMgr.Config()
	sum := s.cfgMgr.Checksum()
	if s.store.HasChecksum(sum) {
		return nil
	}
	rec := domain.ConfigVersionRecord{
		Version:    cfg.Version,
		Revision:   cfg.Revision,
		Checksum:   sum,
		RecordedAt: domain.NowShanghai().Format(time.RFC3339),
		Source:     source,
		Summary:    summary,
		Config:     cfg,
	}
	return s.store.AppendVersion(rec)
}

func (s *Service) recordExternalChange(cfg domain.Config, checksum, source string) error {
	return s.store.AppendVersion(domain.ConfigVersionRecord{
		Version:    cfg.Version,
		Revision:   cfg.Revision,
		Checksum:   checksum,
		RecordedAt: domain.NowShanghai().Format(time.RFC3339),
		Source:     source,
		Summary:    "配置文件被外部修改，监听自动热重载并登记新版本；此后的新请求使用新理由。",
		Config:     cfg,
	})
}

// Submit 执行一次请求路由、持久化记录，并在成功时结算租户预算。
// 同一 Service 的提交串行化，保证“读已用预算 → 闸门判定 → 结算”一致。
func (s *Service) Submit(req domain.ChatRequest) (*domain.RouteRecord, error) {
	s.submitMu.Lock()
	defer s.submitMu.Unlock()

	if req.Role == "" {
		req.Role = domain.RoleUser
	}
	if req.TenantID == "" {
		req.TenantID = "tenant-demo"
	}
	if req.UserID == "" {
		req.UserID = "user-anon"
	}

	cfg := s.cfgMgr.Config()
	spentBefore := s.store.TenantSpent(req.TenantID)
	rec := s.engine.Route(router.Input{
		Request:           req,
		Config:            cfg,
		ConfigChecksum:    s.cfgMgr.Checksum(),
		TenantSpentBefore: spentBefore,
		RecordID:          req.ID,
	})
	if err := s.store.AppendRecord(*rec); err != nil {
		return rec, err
	}
	if rec.Status == domain.StatusRouted && rec.Response != nil {
		if err := s.store.Settle(req.TenantID, rec.Budget.ActualCostUSD); err != nil {
			return rec, err
		}
	}
	return rec, nil
}

// ApplyPreset 应用内置配置预设，分配新版本号、写配置文件并追加版本记录。
func (s *Service) ApplyPreset(name, source, summary string) (*domain.ConfigVersionRecord, error) {
	s.submitMu.Lock()
	defer s.submitMu.Unlock()

	current := s.cfgMgr.Config()
	versions := s.store.Versions()
	at := domain.NowShanghai()
	versionID := configstore.NextVersionID(versions, at)
	revision := configstore.NextRevision(versions, current)
	next, changedKeys, presetSummary, err := configstore.ApplyPreset(current, name, versionID, revision, at)
	if err != nil {
		return nil, err
	}
	if summary != "" {
		presetSummary = summary
	}
	if err := s.cfgMgr.Replace(next); err != nil {
		return nil, err
	}
	vr := domain.ConfigVersionRecord{
		Version:     next.Version,
		Revision:    next.Revision,
		Checksum:    domain.Checksum(next),
		RecordedAt:  at.Format(time.RFC3339),
		Source:      source,
		Summary:     presetSummary,
		ChangedKeys: changedKeys,
		Config:      next,
	}
	if err := s.store.AppendVersion(vr); err != nil {
		return nil, err
	}
	return &vr, nil
}

// UpdateConfig 用调用方提交的完整配置替换当前配置，并强制分配新的版本号。
func (s *Service) UpdateConfig(next domain.Config, source, summary string) (*domain.ConfigVersionRecord, error) {
	s.submitMu.Lock()
	defer s.submitMu.Unlock()

	if err := configstore.Validate(next); err != nil {
		return nil, err
	}
	versions := s.store.Versions()
	at := domain.NowShanghai()
	next.Version = configstore.NextVersionID(versions, at)
	next.Revision = configstore.NextRevision(versions, s.cfgMgr.Config())
	next.UpdatedAt = at.Format(time.RFC3339)
	if source == "" {
		source = "api"
	}
	next.Source = source
	if summary == "" {
		summary = "通过 API 提交完整配置，已校验并生成新版本。"
	}
	if err := s.cfgMgr.Replace(next); err != nil {
		return nil, err
	}
	vr := domain.ConfigVersionRecord{
		Version:    next.Version,
		Revision:   next.Revision,
		Checksum:   domain.Checksum(next),
		RecordedAt: at.Format(time.RFC3339),
		Source:     source,
		Summary:    summary,
		Config:     next,
	}
	if err := s.store.AppendVersion(vr); err != nil {
		return nil, err
	}
	return &vr, nil
}

// ReloadConfig 手动触发配置文件重载。
func (s *Service) ReloadConfig() (domain.Config, bool, error) {
	return s.cfgMgr.Reload()
}
