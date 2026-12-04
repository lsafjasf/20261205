package retention

import (
	"testing"
	"time"
)

func testPolicy() Policy {
	return Policy{
		Revision:  1,
		UpdatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		Defaults: Rules{
			Prompt:     SpanOf(336 * time.Hour),
			Attachment: SpanOf(168 * time.Hour),
			Summary:    SpanOf(720 * time.Hour),
			Recovery:   SpanOf(72 * time.Hour),
		},
		Features: map[string]Rules{
			"support": {
				Prompt:   SpanOf(168 * time.Hour),
				Recovery: SpanOf(48 * time.Hour),
			},
			"compliance": {
				Prompt:   SpanOf(2160 * time.Hour),
				Recovery: SpanOf(168 * time.Hour),
			},
		},
		Tenants: map[string]Rules{
			"acme": {
				Prompt:   SpanOf(336 * time.Hour),
				Recovery: SpanOf(72 * time.Hour),
			},
			"globex": {
				Recovery: SpanOf(24 * time.Hour),
			},
		},
		Users: map[string]Rules{
			"u-1002": {
				Prompt:   SpanOf(48 * time.Hour),
				Recovery: SpanOf(24 * time.Hour),
			},
		},
	}
}

func testArtifact(id, tenant, user, feature string, kind Kind) Artifact {
	return Artifact{
		ID:        id,
		TenantID:  tenant,
		UserID:    user,
		FeatureID: feature,
		Kind:      kind,
		CreatedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
		SizeBytes: 1024,
		Label:     "mock artifact",
	}
}

func testState(policy Policy, artifacts ...Artifact) *State {
	return &State{
		SchemaVersion: SchemaVersion,
		SeededAt:      policy.UpdatedAt,
		UpdatedAt:     policy.UpdatedAt,
		Policy:        policy,
		Artifacts:     artifacts,
	}
}

func TestResolvePolicyFieldPrecedence(t *testing.T) {
	policy := testPolicy()
	userPolicy := testArtifact("a", "acme", "u-1002", "support", KindPrompt)
	resolved, err := Resolve(policy, userPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Retention.Duration() != 48*time.Hour {
		t.Fatalf("retention = %s, want 48h", resolved.Retention)
	}
	if resolved.RetentionSource != "user:u-1002" {
		t.Fatalf("retention source = %q", resolved.RetentionSource)
	}
	if resolved.Recovery.Duration() != 24*time.Hour {
		t.Fatalf("recovery = %s, want 24h", resolved.Recovery)
	}
	if resolved.RecoverySource != "user:u-1002" {
		t.Fatalf("recovery source = %q", resolved.RecoverySource)
	}

	tenantAndFeature := testArtifact("b", "globex", "u-2001", "compliance", KindPrompt)
	resolved, err = Resolve(policy, tenantAndFeature)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Retention.Duration() != 2160*time.Hour {
		t.Fatalf("feature fallback retention = %s", resolved.Retention)
	}
	if resolved.RetentionSource != "feature:compliance" {
		t.Fatalf("retention source = %q", resolved.RetentionSource)
	}
	if resolved.Recovery.Duration() != 24*time.Hour {
		t.Fatalf("tenant should override feature recovery, got %s", resolved.Recovery)
	}
	if resolved.RecoverySource != "tenant:globex" {
		t.Fatalf("recovery source = %q", resolved.RecoverySource)
	}
}

func TestResolveDefaultsForMissingScopes(t *testing.T) {
	policy := testPolicy()
	artifact := testArtifact("c", "initech", "u-3001", "doc", KindSummary)
	resolved, err := Resolve(policy, artifact)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Retention.Duration() != 720*time.Hour || resolved.RetentionSource != "default" {
		t.Fatalf("retention = %s from %s", resolved.Retention, resolved.RetentionSource)
	}
	if resolved.Recovery.Duration() != 72*time.Hour || resolved.RecoverySource != "default" {
		t.Fatalf("recovery = %s from %s", resolved.Recovery, resolved.RecoverySource)
	}
}

func TestPolicyValidationRejectsIncompleteDefaults(t *testing.T) {
	policy := testPolicy()
	policy.Defaults.Summary = nil
	if err := policy.Validate(); err == nil {
		t.Fatal("expected incomplete defaults to fail validation")
	}
}
