package probe

import (
	"context"
	"net/http/httptest"
	"testing"

	"retirementcalendar/internal/domain"
)

func TestHTTPProberUsesLocalMock(t *testing.T) {
	models := map[string]domain.Model{
		"next-agent-3": {
			ID:           "next-agent-3",
			Capabilities: []string{"tool.call", "parallel_tool_call"},
			Mock: &domain.MockCapabilityProfile{
				Status:              "ok",
				UnknownCapabilities: []string{"parallel_tool_call"},
			},
		},
	}
	lookup := func(id string) (domain.Model, bool) {
		model, ok := models[id]
		return model, ok
	}
	server := httptest.NewServer(MockHandler(lookup))
	defer server.Close()

	prober := NewHTTPProber(server.URL)
	result, err := prober.Probe(context.Background(), "next-agent-3")
	if err != nil {
		t.Fatal(err)
	}
	if result.Source != "local-mock" || result.Status != "ok" {
		t.Fatalf("unexpected probe result: %+v", result)
	}
	if len(result.UnknownCapabilities) != 1 || result.UnknownCapabilities[0] != "parallel_tool_call" {
		t.Fatalf("unknown capabilities = %#v", result.UnknownCapabilities)
	}
}

func TestHTTPProberUnknownModelIsNotCompatible(t *testing.T) {
	lookup := func(string) (domain.Model, bool) { return domain.Model{}, false }
	server := httptest.NewServer(MockHandler(lookup))
	defer server.Close()

	prober := NewHTTPProber(server.URL)
	result, err := prober.Probe(context.Background(), "missing-model")
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "unknown" {
		t.Fatalf("status = %q, want unknown", result.Status)
	}
	compatibility := domain.AssessCompatibility("missing-model", []string{"text.generate"}, result, nil)
	if compatibility.State != domain.CompatibilityUnknown {
		t.Fatalf("compatibility = %q, want unknown", compatibility.State)
	}
}
