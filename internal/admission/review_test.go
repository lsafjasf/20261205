package admission

import (
	"errors"
	"testing"
)

type stubCompat struct {
	reports map[string]CompatReport
}

func (s stubCompat) CompatReport(id string) (*CompatReport, error) {
	if r, ok := s.reports[id]; ok {
		return &r, nil
	}
	return nil, errors.New("no sample")
}

func testRequirements() Requirements {
	return Requirements{
		RequiredRegions:      []string{"cn-east", "cn-north"},
		RequiredCapabilities: []string{"compute", "storage"},
		MinPriceVersion:      "v2.0",
		MaxRTOMinutes:        60,
		MaxRPOMinutes:        15,
		MinAPIVersion:        "v2.0",
	}
}

func fullSupplier(id string) Supplier {
	return Supplier{
		ID:   id,
		Name: id,
		Evidence: Evidence{
			Regions:       []string{"cn-east", "cn-north"},
			Capabilities:  []string{"compute", "storage"},
			PriceVersion:  "v2.1",
			Recovery:      &RecoveryMetrics{RTOMinutes: 30, RPOMinutes: 10, LastDrill: "2026-10-01"},
			Compatibility: &CompatReport{APIVersion: "v2.3.0", Passed: []string{"GET /v2/orders"}},
		},
	}
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewService(NewStore(t.TempDir()), stubCompat{})
}

func setupClosedReview(t *testing.T, svc *Service, suppliers ...Supplier) Review {
	t.Helper()
	var ids []string
	for _, sup := range suppliers {
		if err := svc.UpsertSupplier(sup); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sup.ID)
	}
	if _, err := svc.CreateReview("r1", testRequirements(), ids); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Evaluate("r1"); err != nil {
		t.Fatal(err)
	}
	review, err := svc.Close("r1")
	if err != nil {
		t.Fatal(err)
	}
	return review
}
