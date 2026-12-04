package retention

import (
	"testing"
	"time"
)

func shortPolicy() Policy {
	return Policy{
		Revision:  1,
		UpdatedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
		Defaults: Rules{
			Prompt:     SpanOf(24 * time.Hour),
			Attachment: SpanOf(24 * time.Hour),
			Summary:    SpanOf(24 * time.Hour),
			Recovery:   SpanOf(12 * time.Hour),
		},
	}
}

func TestPurgeScopeModes(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	policy := shortPolicy()
	due := testArtifact("due", "acme", "u-1001", "support", KindPrompt)
	due.CreatedAt = now.Add(-50 * time.Hour)
	pending := testArtifact("pending", "acme", "u-1001", "support", KindAttachment)
	pending.CreatedAt = now.Add(-30 * time.Hour)
	active := testArtifact("active", "globex", "u-2001", "sales", KindSummary)
	active.CreatedAt = now.Add(-1 * time.Hour)
	state := testState(policy, due, pending, active)

	report, err := Purge(state, state.Policy, now, now, Filter{}, PurgeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Mode != "due" || report.Summary.Total != 1 || report.Candidates[0].ID != due.ID {
		t.Fatalf("due scope = %+v", report)
	}
	if len(state.PurgeLedger) != 0 {
		t.Fatal("dry-run must not mutate the purge ledger")
	}

	report, err = Purge(state, state.Policy, now, now, Filter{}, PurgeOptions{Execute: true, IncludePending: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Mode != "due_and_pending" || report.Summary.Total != 2 {
		t.Fatalf("pending scope mode=%s total=%d", report.Mode, report.Summary.Total)
	}
	if len(state.PurgeLedger) != 2 {
		t.Fatalf("ledger = %d, want 2", len(state.PurgeLedger))
	}

	report, err = Purge(state, state.Policy, now, now, Filter{}, PurgeOptions{Execute: true, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Total != 1 || report.Candidates[0].ID != active.ID {
		t.Fatalf("force scope = %+v", report.Candidates)
	}
	if len(state.PurgeLedger) != 3 {
		t.Fatalf("ledger = %d, want 3", len(state.PurgeLedger))
	}
}

func TestPurgeFilter(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	policy := shortPolicy()
	acmeArtifact := testArtifact("acme", "acme", "u-1001", "support", KindPrompt)
	acmeArtifact.CreatedAt = now.Add(-50 * time.Hour)
	globexArtifact := testArtifact("globex", "globex", "u-2001", "support", KindPrompt)
	globexArtifact.CreatedAt = now.Add(-50 * time.Hour)
	state := testState(policy, acmeArtifact, globexArtifact)

	report, err := Purge(state, state.Policy, now, now, Filter{TenantID: "acme"}, PurgeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Total != 1 || report.Candidates[0].ID != acmeArtifact.ID {
		t.Fatalf("filtered candidates = %+v", report.Candidates)
	}
}
