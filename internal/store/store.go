// Package store 把路由记录、配置版本日志与租户预算台账持久化为 JSON 文件。
// 所有写操作走“临时文件 + rename”原子替换，进程内用互斥锁保证并发安全。
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"modelpanel/internal/domain"
)

const (
	RecordsFile  = "routing_records.json"
	VersionsFile = "config_versions.json"
	BudgetFile   = "budget_state.json"
)

// Store 是 JSON 文件支撑的只读/追加存储。
type Store struct {
	mu           sync.RWMutex
	dataDir      string
	recordsPath  string
	versionsPath string
	budgetPath   string

	records  []domain.RouteRecord
	versions []domain.ConfigVersionRecord
	budget   domain.BudgetState
}

// New 打开（必要时创建）数据目录并载入已有 JSON。
func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s: %w", dataDir, err)
	}
	s := &Store{
		dataDir:      dataDir,
		recordsPath:  filepath.Join(dataDir, RecordsFile),
		versionsPath: filepath.Join(dataDir, VersionsFile),
		budgetPath:   filepath.Join(dataDir, BudgetFile),
	}
	s.budget = domain.BudgetState{
		Day:      domain.NowShanghai().Format("2006-01-02"),
		Timezone: "Asia/Shanghai",
		Tenants:  map[string]domain.TenantBudget{},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	if raw, err := os.ReadFile(s.recordsPath); err == nil {
		var f domain.RecordsFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return fmt.Errorf("解析 %s: %w", RecordsFile, err)
		}
		s.records = f.Records
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("读取 %s: %w", RecordsFile, err)
	}
	if raw, err := os.ReadFile(s.versionsPath); err == nil {
		var f domain.VersionsFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return fmt.Errorf("解析 %s: %w", VersionsFile, err)
		}
		s.versions = f.Versions
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("读取 %s: %w", VersionsFile, err)
	}
	if raw, err := os.ReadFile(s.budgetPath); err == nil {
		var b domain.BudgetState
		if err := json.Unmarshal(raw, &b); err != nil {
			return fmt.Errorf("解析 %s: %w", BudgetFile, err)
		}
		s.budget = b
		if s.budget.Tenants == nil {
			s.budget.Tenants = map[string]domain.TenantBudget{}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("读取 %s: %w", BudgetFile, err)
	}
	s.rolloverDayLocked(domain.NowShanghai())
	return nil
}

// rolloverDayLocked 在跨天或时区变化时清空当日台账（调用方持锁或在初始化时）。
func (s *Store) rolloverDayLocked(now time.Time) {
	day := now.In(domain.ShanghaiLocation()).Format("2006-01-02")
	if s.budget.Day != day {
		s.budget.Day = day
		s.budget.Timezone = "Asia/Shanghai"
		s.budget.Tenants = map[string]domain.TenantBudget{}
		s.budget.UpdatedAt = now.Format(time.RFC3339)
	}
}

// Reset 清空内存与三个 JSON 文件（demo 重放剧本时使用）。
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = nil
	s.versions = nil
	s.budget = domain.BudgetState{
		Day:      domain.NowShanghai().Format("2006-01-02"),
		Timezone: "Asia/Shanghai",
		Tenants:  map[string]domain.TenantBudget{},
	}
	for _, p := range []string{s.recordsPath, s.versionsPath, s.budgetPath} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// AppendRecord 追加一条路由记录并全量重写记录文件。
func (s *Store) AppendRecord(rec domain.RouteRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, rec)
	f := domain.RecordsFile{UpdatedAt: domain.NowShanghai().Format(time.RFC3339), Count: len(s.records), Records: s.records}
	return writeJSONAtomic(s.recordsPath, f)
}

// Records 返回路由记录；limit>0 时只返回最近 limit 条，顺序为最新在前。
func (s *Store) Records(limit int) []domain.RouteRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.RouteRecord, 0, len(s.records))
	for i := len(s.records) - 1; i >= 0; i-- {
		out = append(out, s.records[i])
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// AllRecords 返回按时间正序的全部记录（verify/CLI 使用）。
func (s *Store) AllRecords() []domain.RouteRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.RouteRecord(nil), s.records...)
}

// GetRecord 按 ID 回读单条记录。
func (s *Store) GetRecord(id string) (domain.RouteRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.records {
		if r.ID == id {
			return r, true
		}
	}
	return domain.RouteRecord{}, false
}

// AppendVersion 追加一条配置版本快照。
func (s *Store) AppendVersion(v domain.ConfigVersionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.versions {
		if existing.Checksum == v.Checksum {
			return nil // 同一配置内容不重复记版本
		}
	}
	s.versions = append(s.versions, v)
	f := domain.VersionsFile{UpdatedAt: domain.NowShanghai().Format(time.RFC3339), Count: len(s.versions), Versions: s.versions}
	return writeJSONAtomic(s.versionsPath, f)
}

// Versions 返回全部配置版本（时间正序）。
func (s *Store) Versions() []domain.ConfigVersionRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.ConfigVersionRecord(nil), s.versions...)
}

// HasChecksum 报告某配置指纹是否已有版本记录。
func (s *Store) HasChecksum(checksum string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.versions {
		if v.Checksum == checksum {
			return true
		}
	}
	return false
}

// BudgetSnapshot 返回预算台账副本。
func (s *Store) BudgetSnapshot() domain.BudgetState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.budget
	b.Tenants = make(map[string]domain.TenantBudget, len(s.budget.Tenants))
	for k, v := range s.budget.Tenants {
		b.Tenants[k] = v
	}
	return b
}

// TenantSpent 返回租户当天已花金额（跨天自动清零）。
func (s *Store) TenantSpent(tenantID string) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rolloverDayLocked(domain.NowShanghai())
	return s.budget.Tenants[tenantID].SpentUSD
}

// Settle 把一次成功调用的实际费用计入租户当天台账并落盘。
func (s *Store) Settle(tenantID string, costUSD float64) error {
	if tenantID == "" {
		tenantID = "default-tenant"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := domain.NowShanghai()
	s.rolloverDayLocked(now)
	t := s.budget.Tenants[tenantID]
	t.SpentUSD = domain.RoundMoney(t.SpentUSD + costUSD)
	t.Requests++
	t.UpdatedAt = now.Format(time.RFC3339)
	s.budget.Tenants[tenantID] = t
	s.budget.UpdatedAt = now.Format(time.RFC3339)
	return writeJSONAtomic(s.budgetPath, s.budget)
}

// DataDir 返回数据目录。
func (s *Store) DataDir() string { return s.dataDir }

func writeJSONAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("JSON 序列化失败: %w", err)
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".store-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
