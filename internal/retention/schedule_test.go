package retention

import (
	"testing"
	"time"
)

func TestScheduleStatusWindows(t *testing.T) {
	policy := testPolicy()
	artifact := testArtifact("prompt-1", "acme", "u-1002", "support", KindPrompt)
	// Created at 2026-12-04T00:00Z, retention 48h, recovery 24h.
	deleteAt := artifact.CreatedAt.Add(48 * time.Hour)
	purgeAt := deleteAt.Add(24 * time.Hour)

	tests := []struct {
		name string
		now  time.Time
		want Status
	}{
		{name: "active", now: deleteAt.Add(-time.Minute), want: StatusActive},
		{name: "pending at delete time", now: deleteAt, want: StatusPendingDelete},
		{name: "pending near recovery end", now: purgeAt.Add(-time.Minute), want: StatusPendingDelete},
		{name: "due when recovery ends", now: purgeAt, want: StatusPurgeDue},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			schedule, err := ScheduleArtifact(policy, artifact, test.now, nil)
			if err != nil {
				t.Fatal(err)
			}
			if schedule.Status != test.want {
				t.Fatalf("status at %s = %s, want %s", test.now, schedule.Status, test.want)
			}
			if !schedule.Window.DeleteAt.Equal(deleteAt) {
				t.Fatalf("delete_at = %s, want %s", schedule.Window.DeleteAt, deleteAt)
			}
			if !schedule.Window.RecoverableUntil.Equal(purgeAt) {
				t.Fatalf("recoverable_until = %s, want %s", schedule.Window.RecoverableUntil, purgeAt)
			}
			if !schedule.Window.PurgeAt.Equal(purgeAt) {
				t.Fatalf("purge_at = %s, want %s", schedule.Window.PurgeAt, purgeAt)
			}
		})
	}
}

func TestPurgeLedgerOverridesPolicySchedule(t *testing.T) {
	policy := testPolicy()
	artifact := testArtifact("old-prompt", "acme", "u-1001", "support", KindPrompt)
	purgedAt := artifact.CreatedAt.Add(2 * time.Hour)
	record := &PurgeRecord{
		ArtifactID: artifact.ID,
		PurgedAt:   purgedAt,
		Reason:     "manual purge",
	}
	schedule, err := ScheduleArtifact(policy, artifact, artifact.CreatedAt.Add(time.Hour), record)
	if err != nil {
		t.Fatal(err)
	}
	if schedule.Status != StatusPurged || !schedule.Purged {
		t.Fatalf("ledger artifact status = %s purged=%v", schedule.Status, schedule.Purged)
	}
	if schedule.PurgedAt == nil || !schedule.PurgedAt.Equal(purgedAt) {
		t.Fatalf("purged_at = %v, want %s", schedule.PurgedAt, purgedAt)
	}
}

func TestRecoveryWindowReport(t *testing.T) {
	policy := testPolicy()
	artifact := testArtifact("prompt-2", "acme", "u-1002", "support", KindPrompt)
	schedule, err := ScheduleArtifact(policy, artifact, artifact.CreatedAt, nil)
	if err != nil {
		t.Fatal(err)
	}
	window := schedule.RecoveryWindow()
	if !window.StartsAt.Equal(schedule.Window.DeleteAt) {
		t.Fatalf("window starts at %s, want %s", window.StartsAt, schedule.Window.DeleteAt)
	}
	if !window.EndsAt.Equal(schedule.Window.PurgeAt) {
		t.Fatalf("window ends at %s, want %s", window.EndsAt, schedule.Window.PurgeAt)
	}
	if window.DurationSeconds != int64((24 * time.Hour).Seconds()) {
		t.Fatalf("duration seconds = %d", window.DurationSeconds)
	}
}
