package retention

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSpanJSONRoundTrip(t *testing.T) {
	value := Span(90 * time.Minute)
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `"1h30m0s"` {
		t.Fatalf("encoded span = %s", data)
	}
	var decoded Span
	if err := json.Unmarshal([]byte(`"24h"`), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Duration() != 24*time.Hour || decoded.Seconds() != 86400 {
		t.Fatalf("decoded span = %s (%d)", decoded, decoded.Seconds())
	}
}

func TestDecodeJSONRejectsTrailingContent(t *testing.T) {
	var target map[string]string
	if err := DecodeJSON([]byte(`{"status":"ok"}  `), &target); err != nil {
		t.Fatal(err)
	}
	if target["status"] != "ok" {
		t.Fatalf("decoded target = %+v", target)
	}
	if err := DecodeJSON([]byte(`{"status":"ok"} {"status":"extra"}`), &target); err == nil {
		t.Fatal("expected trailing content error")
	}
}

func TestApplyPatchMergesAndRemovesScopes(t *testing.T) {
	base := testPolicy()
	patch := PolicyPatch{
		Users: map[string]*Rules{
			"u-1002": {Prompt: SpanOf(2 * time.Hour)},
		},
		Tenants: map[string]*Rules{
			"acme": nil,
		},
		Defaults: &Rules{
			Attachment: SpanOf(12 * time.Hour),
		},
	}
	next, err := ApplyPatch(base, patch, base.UpdatedAt.Add(time.Hour), "merge test")
	if err != nil {
		t.Fatal(err)
	}
	userRules := next.Users["u-1002"]
	if userRules.Prompt.Duration() != 2*time.Hour {
		t.Fatalf("user prompt = %s", userRules.Prompt)
	}
	if userRules.Recovery == nil || userRules.Recovery.Duration() != 24*time.Hour {
		t.Fatalf("user recovery did not inherit: %+v", userRules)
	}
	if _, exists := next.Tenants["acme"]; exists {
		t.Fatal("tenant acme override was not removed")
	}
	if next.Defaults.Prompt.Duration() != 336*time.Hour || next.Defaults.Attachment.Duration() != 12*time.Hour {
		t.Fatalf("defaults merge = %+v", next.Defaults)
	}
	if next.Revision != base.Revision+1 || next.Reason != "merge test" {
		t.Fatalf("revision/reason = %d/%q", next.Revision, next.Reason)
	}
}

func TestStateValidationChecksHistoryAndLedger(t *testing.T) {
	base := testPolicy()
	artifact := testArtifact("state-artifact", "acme", "u-1001", "support", KindPrompt)
	current := base.Clone()
	current.Revision = 2
	current.UpdatedAt = base.UpdatedAt.Add(time.Hour)
	state := &State{
		SchemaVersion: SchemaVersion,
		SeededAt:      base.UpdatedAt,
		UpdatedAt:     current.UpdatedAt,
		Policy:        current,
		PolicyHistory: []Policy{base},
		Artifacts:     []Artifact{artifact},
		PurgeLedger: []PurgeRecord{{
			ArtifactID:     artifact.ID,
			TenantID:       artifact.TenantID,
			UserID:         artifact.UserID,
			FeatureID:      artifact.FeatureID,
			Kind:           artifact.Kind,
			PurgedAt:       current.UpdatedAt,
			PolicyRevision: 2,
			Reason:         "test",
		}},
	}
	if err := state.Validate(); err != nil {
		t.Fatal(err)
	}
	state.PolicyHistory = append(state.PolicyHistory, base)
	if err := state.Validate(); err == nil {
		t.Fatal("expected duplicate history revision to fail")
	}
	state.PolicyHistory = []Policy{base}
	state.PurgeLedger[0].TenantID = "globex"
	if err := state.Validate(); err == nil {
		t.Fatal("expected mismatched purge ledger metadata to fail")
	}
}
