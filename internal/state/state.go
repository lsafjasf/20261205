// Package state owns the on-disk workspace layout: tenant actual configs,
// drift/preview/fix reports and the approval JSON queue. Baselines live in
// the immutable baseline.Store under <dataDir>/baselines.
package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/lsafjasf/driftguard/internal/baseline"
	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/validate"
)

// Root is the data directory root for one drift-guard workspace.
type Root struct {
	Dir       string
	Baselines *baseline.Store
}

// Open ensures the data directory exists and returns a Root.
func Open(dataDir string) (*Root, error) {
	if dataDir == "" {
		dataDir = "drift-data"
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	return &Root{Dir: dataDir, Baselines: baseline.New(dataDir)}, nil
}

// Stamp returns a filesystem-safe timestamp for artifact filenames.
func Stamp(t time.Time) string { return t.Format("20060102-150405") }

// NowRFC3339 returns the current local time as RFC3339.
func NowRFC3339() string { return time.Now().Format(time.RFC3339) }

// TenantDir is <dataDir>/tenants/<tenant>.
func (r *Root) TenantDir(tenant string) string {
	return filepath.Join(r.Dir, "tenants", tenant)
}

// ActualPath is the tenant's live actual config envelope.
func (r *Root) ActualPath(tenant string) string {
	return filepath.Join(r.TenantDir(tenant), "actual.json")
}

// BackupActualPath is the backup location created before an auto-fix.
func (r *Root) BackupActualPath(tenant, stamp string) string {
	return filepath.Join(r.TenantDir(tenant), "backups", "actual-"+stamp+".json")
}

// ReportsDir is <dataDir>/reports/<tenant>.
func (r *Root) ReportsDir(tenant string) string {
	return filepath.Join(r.Dir, "reports", tenant)
}

// ApprovalsDir is <dataDir>/approvals/<tenant>.
func (r *Root) ApprovalsDir(tenant string) string {
	return filepath.Join(r.Dir, "approvals", tenant)
}

// ApprovalQueuePath is the stable JSON file holding unfixable drifts.
func (r *Root) ApprovalQueuePath(tenant string) string {
	return filepath.Join(r.ApprovalsDir(tenant), "pending-approvals.json")
}

// ApprovalHistoryPath is the append-only approval decision log.
func (r *Root) ApprovalHistoryPath(tenant string) string {
	return filepath.Join(r.ApprovalsDir(tenant), "approval-history.jsonl")
}

// MockRequestsPath is the seeded local-mock traffic fixture.
func (r *Root) MockRequestsPath() string {
	return filepath.Join(r.Dir, "mock", "requests.json")
}

// LoadActual reads and strictly decodes the tenant actual state.
func (r *Root) LoadActual(tenant string) (*model.ActualState, error) {
	raw, err := os.Open(r.ActualPath(tenant))
	if err != nil {
		return nil, fmt.Errorf("读取租户实际配置失败: %w", err)
	}
	defer raw.Close()
	var state model.ActualState
	if err := validate.DecodeStrict(raw, &state); err != nil {
		return nil, err
	}
	if state.Config.TenantID == "" {
		state.Config.TenantID = tenant
	}
	return &state, nil
}

// SaveActual atomically writes the tenant actual state.
func (r *Root) SaveActual(state *model.ActualState) error {
	path := r.ActualPath(state.TenantID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return WriteJSONAtomic(path, state)
}

// BackupActual copies the current actual.json to a timestamped backup and
// returns the backup path. It is called before any automatic remediation.
func (r *Root) BackupActual(tenant, stamp string) (string, error) {
	src := r.ActualPath(tenant)
	raw, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	dst := r.BackupActualPath(tenant, stamp)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		return "", err
	}
	return dst, nil
}

// WriteJSONAtomic marshals v as indented JSON and atomically replaces path.
func WriteJSONAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReadJSON decodes a JSON file into dst.
func (r *Root) ReadJSON(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

// WriteDriftReport persists a timestamped copy and the latest pointer.
func (r *Root) WriteDriftReport(report *model.Report, stamp string) (string, string, error) {
	dir := r.ReportsDir(report.TenantID)
	tsPath := filepath.Join(dir, "drift-"+stamp+".json")
	latestPath := filepath.Join(dir, "drift-latest.json")
	if err := WriteJSONAtomic(tsPath, report); err != nil {
		return "", "", err
	}
	if err := WriteJSONAtomic(latestPath, report); err != nil {
		return "", "", err
	}
	return tsPath, latestPath, nil
}

// LoadLatestDriftReport reads drift-latest.json.
func (r *Root) LoadLatestDriftReport(tenant string) (*model.Report, error) {
	var report model.Report
	if err := r.ReadJSON(filepath.Join(r.ReportsDir(tenant), "drift-latest.json"), &report); err != nil {
		return nil, err
	}
	return &report, nil
}

// WriteFixReport persists a timestamped fix report and the latest pointer.
func (r *Root) WriteFixReport(report *model.FixReport, stamp string) (string, string, error) {
	dir := r.ReportsDir(report.TenantID)
	tsPath := filepath.Join(dir, "fix-"+stamp+".json")
	latestPath := filepath.Join(dir, "fix-latest.json")
	if err := WriteJSONAtomic(tsPath, report); err != nil {
		return "", "", err
	}
	if err := WriteJSONAtomic(latestPath, report); err != nil {
		return "", "", err
	}
	return tsPath, latestPath, nil
}

// LoadLatestFixReport reads fix-latest.json.
func (r *Root) LoadLatestFixReport(tenant string) (*model.FixReport, error) {
	var report model.FixReport
	if err := r.ReadJSON(filepath.Join(r.ReportsDir(tenant), "fix-latest.json"), &report); err != nil {
		return nil, err
	}
	return &report, nil
}

// WriteApprovalQueue writes the stable pending-approvals JSON file plus a
// timestamped snapshot under history/.
func (r *Root) WriteApprovalQueue(queue *model.ApprovalQueue, stamp string) (string, error) {
	dir := r.ApprovalsDir(queue.TenantID)
	if err := WriteJSONAtomic(r.ApprovalQueuePath(queue.TenantID), queue); err != nil {
		return "", err
	}
	snapshot := filepath.Join(dir, "history", "queue-"+stamp+".json")
	if err := WriteJSONAtomic(snapshot, queue); err != nil {
		return "", err
	}
	return r.ApprovalQueuePath(queue.TenantID), nil
}

// LoadApprovalQueue reads the stable approval JSON file.
func (r *Root) LoadApprovalQueue(tenant string) (*model.ApprovalQueue, error) {
	var queue model.ApprovalQueue
	if err := r.ReadJSON(r.ApprovalQueuePath(tenant), &queue); err != nil {
		return nil, err
	}
	return &queue, nil
}

// AppendApprovalHistory appends one JSONL decision/event record.
func (r *Root) AppendApprovalHistory(tenant string, event any) error {
	path := r.ApprovalHistoryPath(tenant)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(line)
	return err
}

// Tenants returns all tenant IDs known from baselines or actual configs.
func (r *Root) Tenants() ([]string, error) {
	seen := map[string]bool{}
	if fromBaselines, err := r.Baselines.Tenants(); err == nil {
		for _, t := range fromBaselines {
			seen[t] = true
		}
	}
	if entries, err := os.ReadDir(filepath.Join(r.Dir, "tenants")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				seen[e.Name()] = true
			}
		}
	}
	var tenants []string
	for t := range seen {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	return tenants, nil
}

// HasData reports whether any tenant workspace exists.
func (r *Root) HasData() bool {
	tenants, err := r.Tenants()
	return err == nil && len(tenants) > 0
}
