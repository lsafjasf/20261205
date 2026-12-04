package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"modelpanel/internal/domain"
	"modelpanel/internal/store"
)

func TestRecordVersionBudgetPersistence(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec := domain.RouteRecord{ID: "r1", Status: domain.StatusRouted, ConfigVersion: "cfg-1", ConfigChecksum: "abc", Budget: domain.BudgetTrace{ActualCostUSD: 0.001}}
	if err := st.AppendRecord(rec); err != nil {
		t.Fatal(err)
	}
	vr := domain.ConfigVersionRecord{Version: "cfg-1", Checksum: "abc", Config: domain.Config{Version: "cfg-1"}}
	if err := st.AppendVersion(vr); err != nil {
		t.Fatal(err)
	}
	if err := st.Settle("tenant-a", 0.001); err != nil {
		t.Fatal(err)
	}

	// 重新打开，验证 JSON 落盘与回读。
	st2, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := st2.GetRecord("r1")
	if !ok || got.ID != "r1" {
		t.Fatalf("记录回读失败: %+v ok=%v", got, ok)
	}
	if len(st2.Records(10)) != 1 || st2.Records(10)[0].ID != "r1" {
		t.Fatalf("Records 列表异常")
	}
	if len(st2.Versions()) != 1 {
		t.Fatalf("版本记录应持久化")
	}
	b := st2.BudgetSnapshot()
	if b.Tenants["tenant-a"].SpentUSD != 0.001 || b.Tenants["tenant-a"].Requests != 1 {
		t.Fatalf("预算台账异常: %+v", b.Tenants["tenant-a"])
	}
	for _, name := range []string{store.RecordsFile, store.VersionsFile, store.BudgetFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("缺少落盘文件 %s: %v", name, err)
		}
	}

	// 同指纹版本不重复记录。
	if err := st2.AppendVersion(vr); err != nil {
		t.Fatal(err)
	}
	if len(st2.Versions()) != 1 {
		t.Fatalf("相同 checksum 的版本不应重复")
	}

	if err := st2.Reset(); err != nil {
		t.Fatal(err)
	}
	if len(st2.AllRecords()) != 0 || len(st2.Versions()) != 0 {
		t.Fatalf("Reset 后内存应清空")
	}
}
