package billing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func defaultRegistry(t *testing.T) *MockRegistry {
	t.Helper()
	registry, err := NewMockRegistry(DefaultMockTools())
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func TestMockReturnsVersionAndResult(t *testing.T) {
	registry := defaultRegistry(t)
	response, err := registry.Invoke(context.Background(), MockRequest{
		ToolKind:    ToolKindBuiltin,
		ToolName:    "summarize",
		ToolVersion: "1.0.0",
		Scenario:    "fail",
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.ToolVersion != "1.0.0" {
		t.Fatalf("version = %q", response.ToolVersion)
	}
	if response.Result != ResultFailure {
		t.Fatalf("result = %q", response.Result)
	}
	if !response.Mock {
		t.Fatal("response should be marked as mock")
	}
}

func TestMockDefaultsToLatestVersionAndOKScenario(t *testing.T) {
	registry := defaultRegistry(t)
	response, err := registry.Invoke(context.Background(), MockRequest{
		ToolKind: ToolKindExternal,
		ToolName: "web_search",
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.ToolVersion != "2.1.0" {
		t.Fatalf("version = %q, want latest 2.1.0", response.ToolVersion)
	}
	if response.Result != ResultSuccess {
		t.Fatalf("result = %q, want success", response.Result)
	}
}

func TestMockRejectsUnknownVersionAndScenario(t *testing.T) {
	registry := defaultRegistry(t)
	_, err := registry.Invoke(context.Background(), MockRequest{
		ToolKind: ToolKindBuiltin, ToolName: "summarize", ToolVersion: "9.9.9",
	})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("unknown version error = %v", err)
	}
	_, err = registry.Invoke(context.Background(), MockRequest{
		ToolKind: ToolKindBuiltin, ToolName: "summarize", Scenario: "explode",
	})
	if !errors.As(err, &validation) {
		t.Fatalf("unknown scenario error = %v", err)
	}
}

func TestHTTPMockClientAndHandler(t *testing.T) {
	registry := defaultRegistry(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ServeMockInvoke(registry, w, r)
	}))
	defer server.Close()

	client := &HTTPMockClient{BaseURL: server.URL}
	response, err := client.Invoke(context.Background(), MockRequest{
		ToolKind: ToolKindCompensation,
		ToolName: "retry_call",
		Scenario: "timeout",
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Result != ResultTimeout || response.ToolVersion != "1.0.0" {
		t.Fatalf("unexpected response: %+v", response)
	}
}
