// Package baseline stores approved configuration baselines as immutable,
// versioned JSON snapshots. History baselines can never be overwritten:
// each version is created with O_CREATE|O_EXCL and mode 0444 inside an
// os.Root (Go 1.24 standard library), and an append-only JSONL history
// records every approval with its content hash.
package baseline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lsafjasf/driftguard/internal/model"
)

// ErrBaselineExists is returned when an approved baseline version already
// exists; callers must approve a new version instead of overwriting.
var ErrBaselineExists = errors.New("历史基线不可覆盖：该版本基线文件已存在")

// Meta is the lightweight listing of one baseline version.
type Meta struct {
	Version    int    `json:"version"`
	File       string `json:"file"`
	SHA256     string `json:"sha256"`
	ApprovedAt string `json:"approvedAt"`
	ApprovedBy string `json:"approvedBy"`
}

// HistoryEvent is one append-only baseline approval record.
type HistoryEvent struct {
	Version    int    `json:"version"`
	File       string `json:"file"`
	SHA256     string `json:"sha256"`
	PrevSHA256 string `json:"prevSha256,omitempty"`
	ApprovedAt string `json:"approvedAt"`
	ApprovedBy string `json:"approvedBy"`
	SavedAt    string `json:"savedAt"`
}

// Store manages `<dataDir>/baselines/<tenant>/vNNNN.json`.
type Store struct {
	rootDir string
}

// New creates a baseline store rooted at dataDir/baselines.
func New(dataDir string) *Store {
	return &Store{rootDir: filepath.Join(dataDir, "baselines")}
}

// TenantDir returns the directory for one tenant's baselines.
func (s *Store) TenantDir(tenant string) string {
	return filepath.Join(s.rootDir, tenant)
}

// FilePath returns the absolute path of a versioned baseline file.
func (s *Store) FilePath(tenant string, version int) string {
	return filepath.Join(s.TenantDir(tenant), fmt.Sprintf("v%04d.json", version))
}

// HistoryPath returns the append-only history JSONL path.
func (s *Store) HistoryPath(tenant string) string {
	return filepath.Join(s.TenantDir(tenant), "history.jsonl")
}

// ConfigHash returns the SHA-256 hex digest of the canonical JSON config.
func ConfigHash(cfg model.Config) (string, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// FileHash returns the SHA-256 hex digest of a file's bytes.
func FileHash(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Save persists b as a new immutable version. If b.Version is zero the next
// sequence number is assigned. It fails with ErrBaselineExists when the
// target version file already exists.
func (s *Store) Save(b *model.Baseline) error {
	if b.TenantID == "" {
		return errors.New("基线缺少 tenantId")
	}
	if b.Version <= 0 {
		metas, err := s.List(b.TenantID)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, m := range metas {
			if m.Version >= b.Version {
				b.Version = m.Version + 1
			}
		}
		if b.Version <= 0 {
			b.Version = 1
		}
	}
	hash, err := ConfigHash(b.Config)
	if err != nil {
		return err
	}
	b.SHA256 = hash

	dir := s.TenantDir(b.TenantID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	relName := fmt.Sprintf("%s/v%04d.json", b.TenantID, b.Version)
	absPath := filepath.Join(s.rootDir, relName)
	if _, err := os.Stat(absPath); err == nil {
		return fmt.Errorf("%w: %s", ErrBaselineExists, absPath)
	}

	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}

	root, err := os.OpenRoot(s.rootDir)
	if err != nil {
		return fmt.Errorf("打开基线根目录失败: %w", err)
	}
	defer root.Close()

	f, err := root.OpenFile(relName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("%w: %s", ErrBaselineExists, absPath)
		}
		return fmt.Errorf("创建不可变基线文件失败: %w", err)
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	event := HistoryEvent{
		Version:    b.Version,
		File:       absPath,
		SHA256:     b.SHA256,
		PrevSHA256: b.PrevSHA256,
		ApprovedAt: b.ApprovedAt,
		ApprovedBy: b.ApprovedBy,
		SavedAt:    time.Now().Format(time.RFC3339),
	}
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	lf, err := os.OpenFile(s.HistoryPath(b.TenantID), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer lf.Close()
	if _, err := lf.Write(line); err != nil {
		return err
	}
	return nil
}

// List returns all baseline versions for a tenant, sorted ascending.
func (s *Store) List(tenant string) ([]Meta, error) {
	entries, err := os.ReadDir(s.TenantDir(tenant))
	if err != nil {
		return nil, err
	}
	var metas []Meta
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "v") || !strings.HasSuffix(name, ".json") {
			continue
		}
		var version int
		if _, err := fmt.Sscanf(name, "v%04d.json", &version); err != nil {
			continue
		}
		b, err := s.LoadVersion(tenant, version)
		if err != nil {
			return nil, err
		}
		metas = append(metas, Meta{
			Version:    version,
			File:       s.FilePath(tenant, version),
			SHA256:     b.SHA256,
			ApprovedAt: b.ApprovedAt,
			ApprovedBy: b.ApprovedBy,
		})
	}
	sort.Slice(metas, func(i, j int) bool { return metas[i].Version < metas[j].Version })
	return metas, nil
}

// LoadVersion reads and verifies one baseline version.
func (s *Store) LoadVersion(tenant string, version int) (*model.Baseline, error) {
	path := s.FilePath(tenant, version)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var b model.Baseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("基线文件 %s 解析失败: %w", path, err)
	}
	hash, err := ConfigHash(b.Config)
	if err != nil {
		return nil, err
	}
	if b.SHA256 != "" && hash != b.SHA256 {
		return nil, fmt.Errorf("基线 %s 内容哈希校验失败：文件可能被篡改", path)
	}
	return &b, nil
}

// Latest returns the highest-version baseline for a tenant.
func (s *Store) Latest(tenant string) (*model.Baseline, error) {
	metas, err := s.List(tenant)
	if err != nil {
		return nil, err
	}
	if len(metas) == 0 {
		return nil, fmt.Errorf("租户 %q 没有已批准基线，请先执行 baseline approve / seed", tenant)
	}
	return s.LoadVersion(tenant, metas[len(metas)-1].Version)
}

// Tenants lists tenant IDs that have at least one baseline.
func (s *Store) Tenants() ([]string, error) {
	entries, err := os.ReadDir(s.rootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var tenants []string
	for _, entry := range entries {
		if entry.IsDir() {
			tenants = append(tenants, entry.Name())
		}
	}
	sort.Strings(tenants)
	return tenants, nil
}
