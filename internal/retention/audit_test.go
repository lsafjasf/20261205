package retention

import (
	"testing"
	"time"
)

func TestPolicyUpdateRecomputesExpiryAndPersists(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	service := newTestService(t, clock, 0)
	record := createTestRecord(t, service, "session", KindSession, clock.now.Add(-100*24*time.Hour), "session")
	if record.RetentionDays != DefaultPolicy().SessionDays {
		t.Fatalf("initial retention days = %d", record.RetentionDays)
	}

	days := 120
	policy, err := service.UpdatePolicy(PolicyPatch{SessionDays: &days}, "admin")
	if err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	if policy.SessionDays != days {
		t.Fatalf("policy session days = %d, want %d", policy.SessionDays, days)
	}
	updated, err := service.Record("session")
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	wantExpiry := updated.CreatedAt.Add(time.Duration(days) * 24 * time.Hour)
	if !updated.ExpiresAt.Equal(wantExpiry) || updated.RetentionDays != days {
		t.Fatalf("updated record = %+v, want expiry %s and %d days", updated, wantExpiry, days)
	}

	reloaded, err := NewService(service.fs.dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := reloaded.Policy().SessionDays; got != days {
		t.Fatalf("reloaded session days = %d, want %d", got, days)
	}
}

func TestLifecycleOperationsAreAudited(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	service := newTestService(t, clock, 1)
	days := 2
	if _, err := service.UpdatePolicy(PolicyPatch{AttachmentDays: &days}, "admin"); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	createTestRecord(t, service, "audited", KindAttachment, clock.now.Add(-30*24*time.Hour), "audited content")
	hold, err := service.PlaceHold(CreateHoldRequest{RecordID: "audited", Reason: "case-123"}, "legal")
	if err != nil {
		t.Fatalf("PlaceHold: %v", err)
	}
	if _, err := service.Cleanup("cleanup"); err != nil {
		t.Fatalf("Cleanup with hold: %v", err)
	}
	if _, err := service.ReleaseHold(hold.ID, ReleaseHoldRequest{}, "legal"); err != nil {
		t.Fatalf("ReleaseHold: %v", err)
	}
	if _, err := service.Cleanup("cleanup"); err != nil {
		t.Fatalf("Cleanup after release: %v", err)
	}
	if _, err := service.PlaceHold(CreateHoldRequest{RecordID: "audited", Reason: "late"}, "legal"); err == nil {
		t.Fatal("late hold unexpectedly succeeded")
	}
	if _, err := service.Archive("viewer"); err != nil {
		t.Fatalf("Archive: %v", err)
	}

	events, err := service.AuditEvents(1000)
	if err != nil {
		t.Fatalf("AuditEvents: %v", err)
	}
	actions := map[string]bool{}
	lastSeq := int64(0)
	for _, event := range events {
		actions[event.Action] = true
		if event.Seq <= lastSeq {
			t.Fatalf("audit sequence is not increasing: %d after %d", event.Seq, lastSeq)
		}
		lastSeq = event.Seq
	}
	required := []string{
		"record_created",
		"policy_updated",
		"legal_hold_placed",
		"cleanup_batch_started",
		"cache_invalidated",
		"cleanup_batch_completed",
		"legal_hold_released",
		"legal_hold_rejected_purged",
		"cleanup_completed",
		"archive_viewed",
	}
	for _, action := range required {
		if !actions[action] {
			t.Fatalf("audit log is missing action %q", action)
		}
	}
}
