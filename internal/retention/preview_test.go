package retention

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuildPreviewGroupsAndFilter(t *testing.T) {
	policy := testPolicy()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	artifacts := []Artifact{
		testArtifact("p-acme", "acme", "u-1001", "support", KindPrompt),
		testArtifact("a-acme", "acme", "u-1001", "support", KindAttachment),
		testArtifact("s-globex", "globex", "u-2001", "compliance", KindSummary),
	}
	for index := range artifacts {
		artifacts[index].CreatedAt = now.Add(-time.Duration(index+1) * time.Hour)
	}
	state := testState(policy, artifacts...)

	report, err := BuildPreview(state, policy, now, now, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Total != 3 {
		t.Fatalf("total = %d", report.Summary.Total)
	}
	if len(report.Tenants) != 2 || report.Tenants[0].Key != "acme" || report.Tenants[1].Key != "globex" {
		t.Fatalf("tenant groups = %+v", report.Tenants)
	}
	if len(report.Users) != 2 || len(report.Features) != 2 {
		t.Fatalf("user/feature groups = %d/%d", len(report.Users), len(report.Features))
	}
	if report.Artifacts[0].RecoveryWindow.DurationSeconds <= 0 {
		t.Fatalf("recovery window missing: %+v", report.Artifacts[0])
	}

	filtered, err := BuildPreview(state, policy, now, now, Filter{TenantID: "globex", Kind: KindSummary})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Summary.Total != 1 || filtered.Artifacts[0].ID != "s-globex" {
		t.Fatalf("filtered report = %+v", filtered.Artifacts)
	}
}

func TestPreviewJSONIncludesDeletionAndRecoveryFields(t *testing.T) {
	policy := testPolicy()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	artifact := testArtifact("json-artifact", "acme", "u-1002", "support", KindPrompt)
	report, err := BuildPreview(testState(policy, artifact), policy, now, now, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, expected := range []string{
		`"delete_at"`, `"recoverable_until"`, `"purge_at"`, `"recovery_window"`,
		`"retention_source"`, `"status"`,
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("JSON is missing %s", expected)
		}
	}
}
