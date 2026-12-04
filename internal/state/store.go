package state

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Store 以 DataDir 为根管理全部 JSON 状态文件。
//
// 目录布局：
//
//	<data-dir>/
//	  tenants/<tenant>.json          租户记录与阶段进度
//	  jobs/<tenant>-export.json      导出分段检查点
//	  jobs/<tenant>-delete.json      删除分段检查点
//	  audit/<tenant>.jsonl           最小必要审计流水
//	  purge/<tenant>.json            数据清除计划
//	  store/<tenant>/records/        待导出 / 删除的本地样例数据
//	  exports/<tenant>/               分段导出产物 segment-XXX.jsonl
//	  deletions/<tenant>/            分段删除墓碑 segment-XXX.json
//	  locks/<tenant>.lock            租户级运行锁
//	  faults.json                    可选的故障注入计划
type Store struct {
	Root string
}

// NewStore 创建存储根目录与全部子目录。
func NewStore(root string) (*Store, error) {
	if root == "" {
		root = "state"
	}
	s := &Store{Root: root}
	for _, dir := range []string{
		s.TenantDir(), s.JobDir(), s.AuditDir(), s.PurgeDir(),
		s.LockDir(), filepath.Join(s.Root, "store"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建状态目录 %s: %w", dir, err)
		}
	}
	return s, nil
}

func (s *Store) TenantDir() string { return filepath.Join(s.Root, "tenants") }
func (s *Store) JobDir() string    { return filepath.Join(s.Root, "jobs") }
func (s *Store) AuditDir() string  { return filepath.Join(s.Root, "audit") }
func (s *Store) PurgeDir() string  { return filepath.Join(s.Root, "purge") }
func (s *Store) LockDir() string   { return filepath.Join(s.Root, "locks") }
func (s *Store) FaultPath() string { return filepath.Join(s.Root, "faults.json") }

func (s *Store) TenantPath(tenantID string) string {
	return filepath.Join(s.TenantDir(), tenantID+".json")
}

func (s *Store) JobPath(tenantID, kind string) string {
	return filepath.Join(s.JobDir(), tenantID+"-"+kind+".json")
}

func (s *Store) AuditPath(tenantID string) string {
	return filepath.Join(s.AuditDir(), tenantID+".jsonl")
}

func (s *Store) PurgePath(tenantID string) string {
	return filepath.Join(s.PurgeDir(), tenantID+".json")
}

func (s *Store) RecordDir(tenantID string) string {
	return filepath.Join(s.Root, "store", tenantID, "records")
}

func (s *Store) ExportDir(tenantID string) string {
	return filepath.Join(s.Root, "exports", tenantID)
}

func (s *Store) DeleteDir(tenantID string) string {
	return filepath.Join(s.Root, "deletions", tenantID)
}

func (s *Store) LockPath(tenantID string) string {
	return filepath.Join(s.LockDir(), tenantID+".lock")
}

// RelPath 返回相对数据根目录的路径，用于状态页与 JSON 中的可移植引用。
func (s *Store) RelPath(path string) string {
	rel, err := filepath.Rel(s.Root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// SaveJSON 先写临时文件再原子重命名，避免中途崩溃产生半截 JSON。
func SaveJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 %s: %w", path, err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建目录 %s: %w", filepath.Dir(path), err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件 %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("设置权限 %s: %w", path, err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("写入临时文件 %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("同步临时文件 %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件 %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("原子替换 %s: %w", path, err)
	}
	return nil
}

// LoadJSON 读取 JSON；文件不存在时返回 os.ErrNotExist 包装。
func LoadJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, value); err != nil {
		return fmt.Errorf("解析 %s: %w", path, err)
	}
	return nil
}

// WriteFileAtomic 原子写入任意字节（用于 JSONL 分段产物等）。
func WriteFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// AppendAudit 以 JSONL 追加一条最小审计记录。
func (s *Store) AppendAudit(entry AuditEntry) error {
	if entry.TS.IsZero() {
		entry.TS = time.Now().UTC()
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	path := s.AuditPath(entry.TenantID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// ReadAudit 读取全部审计条目（按写入顺序）。
func (s *Store) ReadAudit(tenantID string) ([]AuditEntry, error) {
	f, err := os.Open(s.AuditPath(tenantID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var entries []AuditEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e AuditEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("审计行解析失败: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, scanner.Err()
}

// AuditCount 返回审计行数，供状态页展示。
func (s *Store) AuditCount(tenantID string) int {
	entries, err := s.ReadAudit(tenantID)
	if err != nil {
		return 0
	}
	return len(entries)
}

// LoadFaultPlan 读取可选的 faults.json；不存在时返回空计划。
func (s *Store) LoadFaultPlan() (FaultPlan, error) {
	var plan FaultPlan
	err := LoadJSON(s.FaultPath(), &plan)
	if err != nil {
		if os.IsNotExist(err) {
			return FaultPlan{}, nil
		}
		return plan, err
	}
	return plan, nil
}

// ListRecordIDs 列出租户本地数据记录 ID（文件名排序，保证分段稳定）。
func (s *Store) ListRecordIDs(tenantID string) ([]string, error) {
	entries, err := os.ReadDir(s.RecordDir(tenantID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(e.Name(), ".json"))
	}
	sort.Strings(ids)
	return ids, nil
}

// ResetTenant 删除某租户在数据根下的全部状态与数据产物（演示 / 重跑用）。
func (s *Store) ResetTenant(tenantID string) error {
	targets := []string{
		s.TenantPath(tenantID),
		s.JobPath(tenantID, "export"),
		s.JobPath(tenantID, "delete"),
		s.AuditPath(tenantID),
		s.PurgePath(tenantID),
		s.LockPath(tenantID),
		s.RecordDir(tenantID),
		s.ExportDir(tenantID),
		s.DeleteDir(tenantID),
	}
	for _, p := range targets {
		if err := os.RemoveAll(p); err != nil {
			return fmt.Errorf("清理 %s: %w", p, err)
		}
	}
	return nil
}

// TenantArtifactPaths 返回租户相关 JSON / 产物路径，供状态页与演示输出。
func (s *Store) TenantArtifactPaths(tenantID string) []string {
	return []string{
		s.RelPath(s.TenantPath(tenantID)),
		s.RelPath(s.JobPath(tenantID, "export")),
		s.RelPath(s.JobPath(tenantID, "delete")),
		s.RelPath(s.AuditPath(tenantID)),
		s.RelPath(s.PurgePath(tenantID)),
		s.RelPath(s.ExportDir(tenantID)),
		s.RelPath(s.DeleteDir(tenantID)),
	}
}
