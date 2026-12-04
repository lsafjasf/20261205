package mask

import (
	"strings"
	"testing"

	"audit-export/internal/audit"
)

func TestCorrelationHashDeterministicAndScoped(t *testing.T) {
	m := New(DefaultPolicy())
	h1 := m.CorrelationHash("api_key", "sk-secret-123")
	h2 := m.CorrelationHash("api_key", "sk-secret-123")
	h3 := m.CorrelationHash("token", "sk-secret-123")
	h4 := m.CorrelationHash("api_key", "sk-secret-other")

	if h1 != h2 {
		t.Fatalf("hash not deterministic: %s vs %s", h1, h2)
	}
	if !strings.HasPrefix(h1, "sha256:") || len(h1) != 7+16 {
		t.Fatalf("unexpected hash format: %q", h1)
	}
	if h1 == h3 {
		t.Fatal("hash must be scoped by field name")
	}
	if h1 == h4 {
		t.Fatal("different values must hash differently")
	}
}

func TestDisplayStrategies(t *testing.T) {
	m := New(DefaultPolicy())
	cases := []struct {
		field, value, strategy, want string
	}{
		{"email", "lin.wei@example.com", StrategyPartialEmail, "l***@example.com"},
		{"phone", "13800138000", StrategyPartialPhone, "138****8000"},
		{"client_ip", "203.0.113.24", StrategyPartialIP, "203.0.*.*"},
		{"query", "合同违约条款", StrategyPartialQuery, "合同****"},
		{"api_key", "sk-live-abc", StrategyRedact, "***"},
	}
	for _, tc := range cases {
		got := m.DisplayValue(tc.field, tc.value, tc.strategy)
		if got != tc.want {
			t.Errorf("DisplayValue(%s) = %q, want %q", tc.field, got, tc.want)
		}
	}
}

func TestMaskEventRecursiveAndReport(t *testing.T) {
	m := New(DefaultPolicy())
	ev := audit.Event{
		EventID: "evt-1", TraceID: "chain-1", Kind: audit.KindTool, Status: "error",
		Actor: audit.Actor{UserID: "u-1", Email: "a.b@example.com", Phone: "13900001111"},
		Payload: map[string]any{
			"tool": "http",
			"arguments": map[string]any{
				"url":     "https://example.com",
				"api_key": "sk-nested-secret",
			},
			"tags": []any{"x", "y"},
		},
	}
	masked := m.MaskEvent(ev)

	emailMV, ok := masked.Actor.Email.(MaskedValue)
	if !ok || emailMV.Hash == "" || emailMV.Display != "a***@example.com" {
		t.Fatalf("actor email not masked correctly: %#v", masked.Actor.Email)
	}
	phoneMV, ok := masked.Actor.Phone.(MaskedValue)
	if !ok || phoneMV.Display != "139****1111" {
		t.Fatalf("actor phone not masked correctly: %#v", masked.Actor.Phone)
	}
	args := masked.Payload["arguments"].(map[string]any)
	keyMV, ok := args["api_key"].(MaskedValue)
	if !ok || keyMV.Display != "***" || keyMV.Hash == "" {
		t.Fatalf("nested api_key not masked: %#v", args["api_key"])
	}
	if masked.Payload["tool"] != "http" {
		t.Fatal("non-sensitive field must be preserved")
	}
	if len(masked.MaskedFields) != 3 {
		t.Fatalf("expected 3 masked occurrences, got %d: %+v", len(masked.MaskedFields), masked.MaskedFields)
	}

	report := m.BuildReport("configs/masking_policy.json", []MaskedEvent{masked})
	if report.MaskedOccurrences != 3 {
		t.Fatalf("report occurrences = %d, want 3", report.MaskedOccurrences)
	}
	if len(report.CorrelationKeys) != 3 {
		t.Fatalf("expected 3 correlation groups, got %d", len(report.CorrelationKeys))
	}
	var keyGroup *audit.CorrelationKey
	for i := range report.CorrelationKeys {
		if report.CorrelationKeys[i].Field == "api_key" {
			keyGroup = &report.CorrelationKeys[i]
		}
	}
	if keyGroup == nil || len(keyGroup.Occurrences) != 1 || keyGroup.Occurrences[0].EventID != "evt-1" {
		t.Fatalf("api_key correlation group wrong: %+v", keyGroup)
	}
}

func TestSameValueAcrossEventsSharesHash(t *testing.T) {
	m := New(DefaultPolicy())
	first := m.MaskEvent(audit.Event{EventID: "e1", TraceID: "c1", Kind: audit.KindModel,
		Payload: map[string]any{"api_key": "shared-key"}})
	second := m.MaskEvent(audit.Event{EventID: "e2", TraceID: "c2", Kind: audit.KindPermission,
		Payload: map[string]any{"api_key": "shared-key"}})
	h1 := first.Payload["api_key"].(MaskedValue).Hash
	h2 := second.Payload["api_key"].(MaskedValue).Hash
	if h1 != h2 {
		t.Fatalf("cross-event correlation hash differs: %s vs %s", h1, h2)
	}
}

func TestSaltEnvOverridesFileSalt(t *testing.T) {
	t.Setenv("AUDIT_MASK_SALT", "env-salt-xyz")
	p := DefaultPolicy()
	m := New(p)
	hEnv := m.CorrelationHash("email", "x@y.com")
	t.Setenv("AUDIT_MASK_SALT", "other")
	m2 := New(p)
	if hEnv == m2.CorrelationHash("email", "x@y.com") {
		t.Fatal("salt env change must change hashes")
	}
}
