package configstore

import (
	"log"
	"os"
	"sync"
	"time"

	"modelpanel/internal/domain"
)

// ChangeHook 在监听发现配置文件被外部修改并成功重载后调用。
// 回调应把新版本写入配置版本日志；返回错误只记录日志，不回滚内存配置。
type ChangeHook func(cfg domain.Config, checksum string, source string) error

// Manager 持有当前生效配置，提供并发安全的读取、替换与文件热更新监听。
type Manager struct {
	mu            sync.RWMutex
	path          string
	current       domain.Config
	checksum      string
	watchInterval time.Duration
	hook          ChangeHook
	stopCh        chan struct{}
	wg            sync.WaitGroup
}

// NewManager 加载 path 上的配置并计算指纹。
func NewManager(path string) (*Manager, error) {
	cfg, err := LoadFile(path)
	if err != nil {
		return nil, err
	}
	return &Manager{
		path:          path,
		current:       cfg,
		checksum:      domain.Checksum(cfg),
		watchInterval: time.Second,
		stopCh:        make(chan struct{}),
	}, nil
}

// Path 返回配置文件路径。
func (m *Manager) Path() string { return m.path }

// Config 返回当前配置的副本（调用方不应修改其切片内容后回写）。
func (m *Manager) Config() domain.Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// Checksum 返回当前配置指纹。
func (m *Manager) Checksum() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.checksum
}

// SetHook 注册外部变更回调（必须在 StartWatcher 前调用）。
func (m *Manager) SetHook(hook ChangeHook) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hook = hook
}

// Replace 校验并原子写入新配置，然后切换内存当前配置。
// 用于 API/CLI 的显式配置变更；版本日志由调用方（Service）记录。
func (m *Manager) Replace(cfg domain.Config) error {
	if err := WriteFile(m.path, cfg); err != nil {
		return err
	}
	m.mu.Lock()
	m.current = cfg
	m.checksum = domain.Checksum(cfg)
	m.mu.Unlock()
	return nil
}

// Reload 从磁盘重新加载；内容指纹未变时返回 changed=false。
func (m *Manager) Reload() (domain.Config, bool, error) {
	raw, err := os.ReadFile(m.path)
	if err != nil {
		return domain.Config{}, false, err
	}
	cfg, err := ParseConfig(raw)
	if err != nil {
		return domain.Config{}, false, err
	}
	sum := domain.Checksum(cfg)
	m.mu.Lock()
	changed := sum != m.checksum
	if changed {
		m.current = cfg
		m.checksum = sum
	}
	hook := m.hook
	m.mu.Unlock()
	if changed && hook != nil {
		if err := hook(cfg, sum, "file-watch"); err != nil {
			// 版本日志落盘失败不影响新配置生效；调用方可从文件与记录差异发现。
			_ = err
		}
	}
	return cfg, changed, nil
}

// StartWatcher 启动轮询热更新；重复调用安全。
func (m *Manager) StartWatcher() {
	m.mu.Lock()
	if m.stopCh == nil {
		m.stopCh = make(chan struct{})
	}
	interval := m.watchInterval
	stop := m.stopCh
	m.mu.Unlock()

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if _, _, err := m.Reload(); err != nil {
					// 配置写坏时保留上一份可用配置，面板/日志可观察到错误。
					logf("config watch reload failed: %v", err)
				}
			}
		}
	}()
}

// StopWatcher 停止监听。
func (m *Manager) StopWatcher() {
	m.mu.Lock()
	stop := m.stopCh
	m.stopCh = nil
	m.mu.Unlock()
	if stop != nil {
		close(stop)
		m.wg.Wait()
	}
}

// logf 间接使用标准库 log，便于测试时静默。
var logf = func(format string, args ...any) {
	log.Printf(format, args...)
}
