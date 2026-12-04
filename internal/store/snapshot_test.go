package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

func TestSaveSnapshotRejectsOverwriteAndTamper(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	row := domain.GroupRow{
		GroupKey:         domain.GroupKey{TenantID: "t1", FunctionID: "f1", ModelID: "m1", CacheState: "hit"},
		Events:           1,
		RevenueCents:     100,
		TokenCostCents:   40,
		ToolCostCents:    10,
		CacheCostCents:   5,
		GrossProfitCents: 45,
		EventIDs:         []string{"e1"},
	}
	snap := Snapshot{Version: 1, Period: "2026-12-04", Rows: []domain.GroupRow{row}, Total: row}
	_, err = st.SaveSnapshot(snap)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := st.VerifySnapshot(1); err != nil {
		t.Fatalf("verify clean snapshot: %v", err)
	}

	// O_EXCL must refuse to overwrite the same version file.
	if _, err := st.SaveSnapshot(Snapshot{Version: 1}); err == nil {
		t.Fatal("overwriting an existing snapshot version must fail")
	}

	// Tamper with the on-disk JSON content: verification must detect drift.
	path := filepath.Join(st.Dir(), snapshotsDir, "snapshot-v0001.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(data, []byte(`"revenue_cents": 100`), []byte(`"revenue_cents": 999`), 1)
	if err := os.WriteFile(path, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.VerifySnapshot(1); err == nil {
		t.Fatal("tampered snapshot must fail verification")
	}
}
