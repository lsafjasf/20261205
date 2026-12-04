package service

import (
	"errors"
	"path/filepath"
	"testing"

	"promptmatrix/internal/matrix"
	"promptmatrix/internal/mock"
	"promptmatrix/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, _, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, mock.NewFromMap(nil))
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestRunProducesOneSeedFailure(t *testing.T) {
	svc := newTestService(t)
	_, summary, err := svc.Run("tester", nil, false, "run")
	if err != nil {
		t.Fatalf("seeded matrix should run: %v", err)
	}
	if len(summary.Ran) != 8 {
		t.Fatalf("expected 8 executed combos, got %d", len(summary.Ran))
	}
	if len(summary.Failed) != 1 {
		t.Fatalf("expected 1 seeded failure, got %d", len(summary.Failed))
	}
}

func TestConfirmedResultNotOverwrittenByBatchRun(t *testing.T) {
	svc := newTestService(t)
	key := "formal|fr|pro-b"
	if _, _, err := svc.Run("tester", nil, false, "run"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Confirm("reviewer", key, "accepted"); err != nil {
		t.Fatal(err)
	}

	_, summary, err := svc.Run("tester", nil, false, "run")
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.SkippedConfirmed) != 1 || summary.SkippedConfirmed[0] != key {
		t.Fatalf("confirmed combo should be skipped, got %v", summary.SkippedConfirmed)
	}

	// Force rerun must be able to override the confirmation.
	_, summary, err = svc.Run("tester", []string{key}, true, "run")
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Ran) != 1 {
		t.Fatalf("force run should execute the combo, ran=%v", summary.Ran)
	}
	m, _, _ := svc.Snapshot()
	r := m.ResultByKey()[key]
	if r.Confirmed {
		t.Fatal("force rerun should clear the confirmed flag")
	}
}

func TestSampleUpdateTriggersOnlyAffectedRerun(t *testing.T) {
	svc := newTestService(t)
	if _, _, err := svc.Run("tester", nil, false, "run"); err != nil {
		t.Fatal(err)
	}
	key := "casual|en|mini-a"
	if _, err := svc.UpdateSample("tester", key, "new-expected"); err != nil {
		t.Fatal(err)
	}

	m, _, _ := svc.Snapshot()
	affected := m.AffectedCombos()
	if len(affected) != 1 || affected[0] != key {
		t.Fatalf("only edited combo should be affected, got %v", affected)
	}

	_, summary, err := svc.RerunAffected("tester")
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Ran) != 1 || summary.Ran[0] != key {
		t.Fatalf("incremental rerun should touch only %s, got %v", key, summary.Ran)
	}
	if len(summary.Failed) != 1 {
		t.Fatal("edited expectation mismatches mock response, should fail")
	}
}

func TestBlockingRunReturnsSentinel(t *testing.T) {
	svc := newTestService(t)
	m, _, _ := svc.Snapshot()
	delete(m.Inputs[0].Variables, "tone")
	if _, _, err := svc.UpdateMatrix("tester", m); err != nil {
		t.Fatal(err)
	}
	_, _, err := svc.Run("tester", nil, false, "run")
	if !errors.Is(err, ErrBlocking) {
		t.Fatalf("expected ErrBlocking, got %v", err)
	}
}

func TestRollbackRestoresAndIsAudited(t *testing.T) {
	svc := newTestService(t)
	svc.Run("tester", nil, false, "run")
	key := "casual|en|mini-a"
	svc.UpdateSample("tester", key, "mutated")

	before, _, _ := svc.Snapshot()
	if before.ResultByKey()[key].Expected != "mutated" {
		t.Fatal("precondition: sample should be mutated")
	}
	newVersion, err := svc.Rollback("tester", 1)
	if err != nil {
		t.Fatal(err)
	}
	if newVersion <= 1 {
		t.Fatalf("rollback must create a new version, got %d", newVersion)
	}
	after, _, _ := svc.Snapshot()
	if after.ResultByKey()[key].Expected == "mutated" {
		t.Fatal("rollback should restore the v1 expected value")
	}

	events, err := svc.AuditTrail()
	if err != nil {
		t.Fatal(err)
	}
	sawRollback, sawConfirm := false, false
	for _, ev := range events {
		if ev.Action == store.ActionRollback {
			sawRollback = true
		}
		if ev.Action == store.ActionConfirm {
			sawConfirm = true
		}
	}
	if !sawRollback {
		t.Fatal("rollback must be recorded in the JSON audit trail")
	}

	svc.Confirm("reviewer", key, "note")
	events, _ = svc.AuditTrail()
	for _, ev := range events {
		if ev.Action == store.ActionConfirm {
			sawConfirm = true
		}
	}
	if !sawConfirm {
		t.Fatal("manual confirmation must be recorded in the JSON audit trail")
	}
}

func TestExportAndVerifyRoundTrip(t *testing.T) {
	svc := newTestService(t)
	if _, _, err := svc.Run("tester", nil, false, "run"); err != nil {
		t.Fatal(err)
	}
	manifest, path, err := svc.ExportPackage("tester")
	if err != nil {
		t.Fatal(err)
	}
	if manifest.MatrixHash == "" || len(manifest.Cases) != 8 {
		t.Fatalf("bad manifest: %+v", manifest)
	}

	report, err := VerifyPackage(path)
	if err != nil {
		t.Fatal(err)
	}
	if !report.HashChecksOK {
		t.Fatal("exported package file hashes must verify")
	}
	if report.TotalCases != 8 || report.PassedCases != 7 {
		t.Fatalf("expected 7/8 pass (one seeded failure), got %d/%d",
			report.PassedCases, report.TotalCases)
	}
	if report.OK {
		t.Fatal("verification should fail while the seeded wrong expectation exists")
	}

	// Determinism: exporting twice yields identical zip bytes.
	_, path2, err := svc.ExportPackage("tester")
	if err != nil {
		t.Fatal(err)
	}
	if mustRead(t, path) != mustRead(t, path2) {
		t.Fatal("exported packages must be byte-identical for the same state")
	}
}

func TestUpdateMatrixReconcilesResultRows(t *testing.T) {
	svc := newTestService(t)
	m, _, _ := svc.Snapshot()
	m.Models = []string{"mini-a"} // shrink one axis: 2 inputs x 2 langs x 1 model
	version, updated, err := svc.UpdateMatrix("tester", m)
	if err != nil {
		t.Fatal(err)
	}
	if version == 0 || len(updated.Results) != 4 {
		t.Fatalf("expected 4 reconciled rows, got %d (version %d)",
			len(updated.Results), version)
	}
	var _ = matrix.StatusPending
}

func TestVerifyRejectsTamperedPackage(t *testing.T) {
	svc := newTestService(t)
	_, path, err := svc.ExportPackage("tester")
	if err != nil {
		t.Fatal(err)
	}
	good, err := VerifyPackage(path)
	if err != nil {
		t.Fatal(err)
	}
	if !good.HashChecksOK {
		t.Fatal("freshly exported package must pass hash checks")
	}

	// Rewrite the zip with a mutated matrix.json and confirm verification
	// detects the tampering via its checksum.
	tampered := filepath.Join(t.TempDir(), "tampered.zip")
	if err := tamperZip(path, tampered); err != nil {
		t.Fatal(err)
	}
	report, err := VerifyPackage(tampered)
	if err != nil {
		t.Fatal(err)
	}
	if report.HashChecksOK {
		t.Fatal("tampered package must fail hash verification")
	}
	if report.OK {
		t.Fatal("tampered package must not verify as reproducible")
	}
}
