package retention

import (
	"testing"
	"time"
)

func TestApplyPolicyReportsAffectedObjectsAndRecovery(t *testing.T) {
	policy := testPolicy()
	artifact := testArtifact("prompt-user", "acme", "u-1002", "support", KindPrompt)
	state := testState(policy, artifact)
	now := artifact.CreatedAt.Add(30 * time.Hour)
	patch := PolicyPatch{
		Reason: "expedite user prompt deletion",
		Users: map[string]*Rules{
			"u-1002": {Prompt: SpanOf(1 * time.Hour)},
		},
	}
	next, err := ApplyPatch(state.Policy, patch, now, "")
	if err != nil {
		t.Fatal(err)
	}
	report, err := ApplyPolicy(state, next, now, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Affected) != 1 {
		t.Fatalf("affected = %d, want 1", len(report.Affected))
	}
	change := report.Affected[0]
	if change.ID != artifact.ID {
		t.Fatalf("affected id = %s", change.ID)
	}
	if change.Direction != DirectionEarlier {
		t.Fatalf("direction = %s, want earlier", change.Direction)
	}
	if change.Before.Retention.Duration() != 48*time.Hour {
		t.Fatalf("before retention = %s", change.Before.Retention)
	}
	if change.After.Retention.Duration() != time.Hour {
		t.Fatalf("after retention = %s", change.After.Retention)
	}
	if !change.RecoveryWindow.StartsAt.Equal(change.After.DeleteAt) {
		t.Fatalf("recovery starts = %s, want delete at %s", change.RecoveryWindow.StartsAt, change.After.DeleteAt)
	}
	if change.BeforeStatus != StatusActive || change.AfterStatus != StatusPurgeDue {
		t.Fatalf("status %s -> %s", change.BeforeStatus, change.AfterStatus)
	}
	if state.Policy.Revision != 2 {
		t.Fatalf("policy revision = %d, want 2", state.Policy.Revision)
	}
	if len(state.PolicyHistory) != 1 || state.PolicyHistory[0].Revision != 1 {
		t.Fatalf("policy history = %+v", state.PolicyHistory)
	}
}

func TestRollbackCannotRestoreExecutedPurge(t *testing.T) {
	policy := testPolicy()
	artifact := testArtifact("purge-once", "acme", "u-1001", "support", KindPrompt)
	state := testState(policy, artifact)
	now := artifact.CreatedAt.Add(10 * 24 * time.Hour)

	expedite, err := ApplyPatch(state.Policy, PolicyPatch{
		Reason: "expedite tenant prompt retention",
		Tenants: map[string]*Rules{
			"acme": {Prompt: SpanOf(1 * time.Hour)},
		},
	}, now, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPolicy(state, expedite, now, ""); err != nil {
		t.Fatal(err)
	}
	if state.Policy.Revision != 2 {
		t.Fatalf("revision = %d, want 2", state.Policy.Revision)
	}

	purgeReport, err := Purge(state, state.Policy, now, now, Filter{}, PurgeOptions{Execute: true})
	if err != nil {
		t.Fatal(err)
	}
	if purgeReport.Summary.Total != 1 {
		t.Fatalf("purged candidates = %d, want 1", purgeReport.Summary.Total)
	}
	if len(state.PurgeLedger) != 1 {
		t.Fatalf("ledger entries = %d, want 1", len(state.PurgeLedger))
	}

	rollbackReport, err := RollbackPolicy(state, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(rollbackReport.Immutable) != 1 {
		t.Fatalf("immutable purge details = %d, want 1", len(rollbackReport.Immutable))
	}
	immutable := rollbackReport.Immutable[0]
	if immutable.Restored {
		t.Fatal("purged artifact must not be restored")
	}
	if immutable.HypotheticalStatus != StatusActive {
		t.Fatalf("hypothetical status = %s, want active", immutable.HypotheticalStatus)
	}
	if rollbackReport.Summary.ImmutablePurged != 1 || rollbackReport.Summary.ImmutableChanges != 1 {
		t.Fatalf("immutable summary = %+v", rollbackReport.Summary)
	}
	preview, err := BuildPreview(state, state.Policy, now, now, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Artifacts) != 1 || preview.Artifacts[0].Status != StatusPurged {
		t.Fatalf("preview after rollback = %+v", preview.Artifacts)
	}
	if preview.Artifacts[0].PurgedPolicyRevision != 2 {
		t.Fatalf("purged policy revision = %d, want 2", preview.Artifacts[0].PurgedPolicyRevision)
	}
}
