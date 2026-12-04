package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lsafjasf/unit-econ/internal/domain"
	"github.com/lsafjasf/unit-econ/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return New(st)
}

func TestSeedAndInitialSnapshot(t *testing.T) {
	svc := newTestService(t)
	if err := svc.SeedMockLedger(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if missing := svc.MissingCosts(); len(missing) != 0 {
		t.Fatalf("mock fill must leave no missing costs: %+v", missing)
	}
	snap, err := svc.EnsureSnapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Version != 1 || len(snap.Rows) == 0 {
		t.Fatalf("unexpected initial snapshot: %+v", snap)
	}
	if err := svc.store.VerifySnapshot(1); err != nil {
		t.Fatalf("verify v1: %v", err)
	}
	if snap.EstimatedCount == 0 {
		t.Fatal("expected mock-estimated events to be flagged")
	}
}

func TestLateCostKeepsOriginalSnapshot(t *testing.T) {
	svc := newTestService(t)
	if err := svc.SeedMockLedger(); err != nil {
		t.Fatal(err)
	}
	v1, err := svc.EnsureSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	v1Hash := v1.ContentHash

	voucher := domain.Voucher{ID: "real-vch", EventID: "evt-001", Kind: "cache",
		IssuedBy: "vendor", DocumentNo: "DOC-1"}
	if err := svc.AddVoucher(voucher); err != nil {
		t.Fatal(err)
	}
	report, err := svc.IngestCost(domain.CostRecord{
		EventID: "evt-001", Period: "2026-12-04",
		TokenCents: ptr(999), ToolCents: ptr(7), CacheCents: ptr(0),
		VoucherIDs: []string{"real-vch"},
	})
	if err != nil {
		t.Fatalf("ingest late cost: %v", err)
	}
	if !report.Late || report.NewSnapshotVersion != 2 {
		t.Fatalf("expected late ingest creating v2, got %+v", report)
	}

	old, err := svc.ReadSnapshot(1)
	if err != nil {
		t.Fatal(err)
	}
	if old.ContentHash != v1Hash {
		t.Fatal("original snapshot must remain byte-stable")
	}
	if err := svc.store.VerifySnapshot(1); err != nil {
		t.Fatalf("old snapshot verify: %v", err)
	}
	if err := svc.store.VerifySnapshot(2); err != nil {
		t.Fatalf("new snapshot verify: %v", err)
	}

	path := filepath.Join(svc.Dir(), "snapshots", "snapshot-v0001.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatal("immutable snapshot file missing")
	}
}

func TestZeroCostRequiresRealVoucher(t *testing.T) {
	svc := newTestService(t)
	if err := svc.SeedMockLedger(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnsureSnapshot(); err != nil {
		t.Fatal(err)
	}
	_, err := svc.IngestCost(domain.CostRecord{
		EventID: "evt-002", TokenCents: ptr(10), ToolCents: ptr(0), CacheCents: ptr(0),
	})
	if err == nil || !IsValidation(err) {
		t.Fatalf("expected validation error for voucher-less zero cost, got %v", err)
	}
}

func ptr(v int64) *int64 { return &v }
