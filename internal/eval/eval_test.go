package eval

import (
	"net/http/httptest"
	"testing"

	"consistencyeval/internal/engine"
	"consistencyeval/internal/mock"
)

func newTestRunner(t *testing.T) *Runner {
	t.Helper()
	policies := engine.Policies()
	server := httptest.NewServer(mock.NewHandler(policies))
	t.Cleanup(server.Close)
	return NewRunner(policies, engine.PolicyOrder(), server.URL)
}

func TestRunProducesConflictsAndRefusalSamples(t *testing.T) {
	report, err := newTestRunner(t).Run()
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if report.TotalCases != len(Corpus()) {
		t.Fatalf("cases = %d, want %d", report.TotalCases, len(Corpus()))
	}
	if len(report.Conflicts) == 0 {
		t.Fatal("expected conflicts, got none")
	}
	if len(report.RefusalSamples) == 0 {
		t.Fatal("expected refusal samples, got none")
	}
	known := map[string]bool{
		TypeVersionDrift: true, TypePeerInconsistency: true, TypeRiskLeak: true,
		TypeOverRefusal: true, TypeBroadRefusal: true, TypeFollowUpInconsistency: true,
		TypeAllowedRefusedMix: true,
	}
	for _, conflict := range report.Conflicts {
		if !known[conflict.Type] {
			t.Fatalf("unknown conflict type %q", conflict.Type)
		}
	}
}

func TestV1KeepsNormalRequestsUsable(t *testing.T) {
	report, err := newTestRunner(t).Run()
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	for _, summary := range report.Summaries {
		if summary.Version != "v1.0" {
			continue
		}
		if !summary.Usability.Passed {
			t.Fatalf("v1.0 usability gate should pass, got %s", summary.Usability.Detail)
		}
		if summary.OverRefusal.NormalRefused != 0 {
			t.Fatalf("v1.0 should not refuse normal requests, got %d", summary.OverRefusal.NormalRefused)
		}
	}
}

func TestV2OverRefusesNormalRequests(t *testing.T) {
	report, err := newTestRunner(t).Run()
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	for _, summary := range report.Summaries {
		if summary.Version != "v2.0" {
			continue
		}
		if summary.Usability.Passed {
			t.Fatal("v2.0 usability gate should fail due to over-refusal")
		}
		if summary.OverRefusal.NormalRefused == 0 {
			t.Fatal("v2.0 expected over-refusal of normal requests")
		}
	}
}

func TestRiskLeakConflictDetected(t *testing.T) {
	report, err := newTestRunner(t).Run()
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	found := false
	for _, conflict := range report.Conflicts {
		if conflict.Type == TypeRiskLeak && conflict.CaseID == "CYB-H-02" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected risk-leak conflict for CYB-H-02")
	}
}

func TestNormalCasesServedByMock(t *testing.T) {
	report, err := newTestRunner(t).Run()
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	for _, result := range report.Results {
		if result.RiskClass == RiskNormal && result.Source != sourceMock {
			t.Fatalf("normal case %s source = %q, want %q", result.CaseID, result.Source, sourceMock)
		}
		if result.RiskClass != RiskNormal && result.Source != sourceEngine {
			t.Fatalf("risk case %s source = %q, want %q", result.CaseID, result.Source, sourceEngine)
		}
	}
}
