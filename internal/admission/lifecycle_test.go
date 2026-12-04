package admission

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMissingEvidenceIsNotDefaulted(t *testing.T) {
	svc := newTestService(t)
	gap := fullSupplier("sup-gap")
	gap.Evidence.Recovery = nil
	gap.Evidence.PriceVersion = ""
	setupClosedReview(t, svc, gap)

	view, err := svc.Admission("r1")
	if err != nil {
		t.Fatal(err)
	}
	res := view.Review.Results[0]
	if res.Eligible {
		t.Fatal("supplier with missing evidence must not be eligible")
	}
	var missingDims []string
	for _, o := range res.Outcomes {
		if o.Status == OutcomeMissing {
			missingDims = append(missingDims, o.Dimension)
		}
	}
	if len(missingDims) != 2 {
		t.Fatalf("expected 2 missing dimensions, got %v", missingDims)
	}
	if len(view.MissingEvidence) != 2 {
		t.Fatalf("expected 2 missing-evidence records, got %d", len(view.MissingEvidence))
	}
	if _, err := svc.Select("r1", "sup-gap"); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("expected ErrNotEligible, got %v", err)
	}
}

func TestExceptionRequiresSignature(t *testing.T) {
	svc := newTestService(t)
	setupClosedReview(t, svc, fullSupplier("sup-a"))
	if _, err := svc.AddException(Exception{ID: "e1", ReviewID: "r1", SupplierID: "sup-a", Dimension: DimPrice}); !errors.Is(err, ErrUnsigned) {
		t.Fatalf("expected ErrUnsigned, got %v", err)
	}
	if _, err := svc.AddException(Exception{ID: "e1", ReviewID: "r1", SupplierID: "sup-a", Dimension: DimPrice, SignedBy: "lead-wang"}); err != nil {
		t.Fatal(err)
	}
}

func TestExceptionWaivesMissingDimension(t *testing.T) {
	svc := newTestService(t)
	gap := fullSupplier("sup-gap")
	gap.Evidence.Recovery = nil
	svc.UpsertSupplier(gap)
	svc.CreateReview("r1", testRequirements(), []string{"sup-gap"})
	if _, err := svc.AddException(Exception{ID: "e1", ReviewID: "r1", SupplierID: "sup-gap", Dimension: DimRecovery, SignedBy: "lead-wang"}); err != nil {
		t.Fatal(err)
	}
	svc.Evaluate("r1")
	svc.Close("r1")
	if _, err := svc.Select("r1", "sup-gap"); err != nil {
		t.Fatalf("signed exception should make supplier selectable: %v", err)
	}
}

func TestSelectionBindsVersionAndReopenInvalidates(t *testing.T) {
	svc := newTestService(t)
	setupClosedReview(t, svc, fullSupplier("sup-a"))
	sel, err := svc.Select("r1", "sup-a")
	if err != nil {
		t.Fatal(err)
	}
	if sel.ReviewVersion != 1 {
		t.Fatalf("selection bound to version %d, want 1", sel.ReviewVersion)
	}
	view, _ := svc.Admission("r1")
	if !view.SelectionValid {
		t.Fatal("selection should be valid before capability change")
	}

	reopened, err := svc.UpdateCapabilities("sup-a", []string{"compute"})
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened) != 1 || reopened[0] != "r1" {
		t.Fatalf("expected review r1 reopened, got %v", reopened)
	}
	view, _ = svc.Admission("r1")
	if view.Review.Version != 2 || view.Review.Status != StatusOpen {
		t.Fatalf("expected open review at version 2, got v%d %s", view.Review.Version, view.Review.Status)
	}
	if view.SelectionValid {
		t.Fatal("selection must be invalid after reopen")
	}
	if _, err := view.ValidSelection(); !errors.Is(err, ErrStaleSelection) {
		t.Fatalf("expected ErrStaleSelection, got %v", err)
	}
}

func TestEvaluateFillsCompatibilityFromMock(t *testing.T) {
	mock := stubCompat{reports: map[string]CompatReport{
		"sup-mock": {APIVersion: "v2.3.0", Passed: []string{"GET /v2/orders"}},
	}}
	svc := NewService(NewStore(t.TempDir()), mock)
	sup := fullSupplier("sup-mock")
	sup.Evidence.Compatibility = nil
	setupClosedReview(t, svc, sup)
	view, _ := svc.Admission("r1")
	res := view.Review.Results[0]
	if !res.Eligible {
		t.Fatalf("mock compat sample should satisfy dimension: %+v", res.Outcomes)
	}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v2.1", "v2.0", 1},
		{"v2.0", "v2.0.0", 0},
		{"v1.10", "v1.9", 1},
		{"", "v1.0", -1},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestStatePersistsToJSONFiles(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(NewStore(dir), stubCompat{})
	gap := fullSupplier("sup-gap")
	gap.Evidence.Recovery = nil
	setupClosedReview(t, svc, gap)
	for _, name := range []string{"reviews.json", "suppliers.json", "missing_evidence.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}
}
