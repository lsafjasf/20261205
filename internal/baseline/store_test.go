package baseline_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lsafjasf/driftguard/internal/baseline"
	"github.com/lsafjasf/driftguard/internal/seed"
)

func TestSaveIsImmutableVersionedAndHashed(t *testing.T) {
	dir := t.TempDir()
	store := baseline.New(dir)

	b1 := seed.Baseline()
	if err := store.Save(b1); err != nil {
		t.Fatalf("保存 v1 失败: %v", err)
	}
	if b1.Version != 1 || b1.SHA256 == "" {
		t.Fatalf("v1 版本/哈希未填充: %+v", b1)
	}
	path := store.FilePath(seed.TenantID, 1)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o444 {
		t.Fatalf("基线文件权限应为 0444，实际 %o", perm)
	}

	dup := seed.Baseline() // 显式 v1，必须拒绝覆盖
	if err := store.Save(dup); !errors.Is(err, baseline.ErrBaselineExists) {
		t.Fatalf("重复版本应返回 ErrBaselineExists，got %v", err)
	}

	if os.Geteuid() != 0 {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err == nil {
			_ = f.Close()
			t.Fatal("0444 基线文件不应能以写方式打开")
		}
	}

	b2 := seed.Baseline()
	b2.Version = 0
	b2.ApprovedAt = time.Now().Format(time.RFC3339)
	b2.ApprovedBy = "reviewer-li"
	if err := store.Save(b2); err != nil {
		t.Fatalf("追加 v2 失败: %v", err)
	}
	if b2.Version != 2 {
		t.Fatalf("自动版本号应为 2，got %d", b2.Version)
	}
	latest, err := store.Latest(seed.TenantID)
	if err != nil || latest.Version != 2 {
		t.Fatalf("Latest 应返回 v2: %+v err=%v", latest, err)
	}
	metas, err := store.List(seed.TenantID)
	if err != nil || len(metas) != 2 {
		t.Fatalf("List 应有 2 个版本: %+v err=%v", metas, err)
	}
	tenants, err := store.Tenants()
	if err != nil || len(tenants) != 1 || tenants[0] != seed.TenantID {
		t.Fatalf("Tenants 异常: %+v err=%v", tenants, err)
	}
	history, err := os.ReadFile(store.HistoryPath(seed.TenantID))
	if err != nil || strings.Count(string(history), "\n") != 2 {
		t.Fatalf("history.jsonl 应含 2 条事件: %v err=%v", history, err)
	}
}

func TestLoadVersionDetectsConfigTampering(t *testing.T) {
	dir := t.TempDir()
	store := baseline.New(dir)
	if err := store.Save(seed.Baseline()); err != nil {
		t.Fatal(err)
	}
	path := store.FilePath(seed.TenantID, 1)
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	config := doc["config"].(map[string]any)
	config["tenantName"] = "被篡改的租户名"
	tampered, _ := json.Marshal(doc)
	if err := os.WriteFile(path, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadVersion(seed.TenantID, 1); err == nil {
		t.Fatal("配置内容被篡改后哈希校验应失败")
	}
}
