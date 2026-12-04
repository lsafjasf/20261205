package gate

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestLoadPolicyRejectsBadThreshold(t *testing.T) {
	path := writeTemp(t, "policy.json", `{
		"categories": {"injection": {"name": "Injection", "critical": true,
			"min_samples": 10, "max_failure_rate": 1.5}}
	}`)
	if _, err := LoadPolicy(path); err == nil {
		t.Fatal("expected error for out-of-range threshold")
	}
}

func TestLoadPolicyRejectsUnknownFields(t *testing.T) {
	path := writeTemp(t, "policy.json", `{
		"categories": {"injection": {"name": "Injection", "critical": true,
			"min_samples": 10, "max_failure_rate": 0.01, "unexpected": true}}
	}`)
	if _, err := LoadPolicy(path); err == nil {
		t.Fatal("expected strict decode error for unknown field")
	}
}

func TestLoadExemptionsRejectsMissingOwner(t *testing.T) {
	path := writeTemp(t, "exemptions.json", `{
		"exemptions": [{"id": "EXM-1", "category": "injection",
			"expires_at": "2027-01-01T00:00:00Z"}]
	}`)
	if _, err := LoadExemptions(path); err == nil {
		t.Fatal("expected error for exemption without owner")
	}
}

func TestJSONRoundTrip(t *testing.T) {
	report := Report{Decision: DecisionPassed, Scenario: "unit"}
	path := filepath.Join(t.TempDir(), "nested", "result.json")
	if err := WriteJSON(report, path); err != nil {
		t.Fatalf("write json: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected json output at %s: %v", path, err)
	}
}

func TestHTMLWrite(t *testing.T) {
	report := Report{Decision: DecisionBlocked, Scenario: "unit",
		Results: []CategoryResult{{Category: CategoryInjection, Name: "Injection",
			Status: CategoryThresholdBreached, Blocking: true}}}
	path := filepath.Join(t.TempDir(), "release.html")
	if err := WriteHTML(report, path); err != nil {
		t.Fatalf("write html: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read html: %v", err)
	}
	if len(content) == 0 {
		t.Fatal("release page is empty")
	}
}
