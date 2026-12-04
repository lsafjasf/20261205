package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type MockRequest struct {
	AccountID   string          `json:"account_id,omitempty"`
	ToolKind    ToolKind        `json:"tool_kind"`
	ToolName    string          `json:"tool_name"`
	ToolVersion string          `json:"tool_version,omitempty"`
	Scenario    string          `json:"scenario,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

// MockResponse is the local stand-in for a real tool result. The mock, not the
// caller, decides which tool version ran and what the call result was.
type MockResponse struct {
	Mock        bool       `json:"mock"`
	ToolKind    ToolKind   `json:"tool_kind"`
	ToolName    string     `json:"tool_name"`
	ToolVersion string     `json:"tool_version"`
	Scenario    string     `json:"scenario"`
	Result      CallResult `json:"result"`
	Message     string     `json:"message,omitempty"`
	LatencyMS   int        `json:"latency_ms,omitempty"`
}

type MockClient interface {
	Invoke(ctx context.Context, req MockRequest) (MockResponse, error)
}

type MockVersion struct {
	Version   string                `json:"version"`
	Scenarios map[string]CallResult `json:"scenarios"`
}

type MockTool struct {
	Kind     ToolKind      `json:"kind"`
	Name     string        `json:"name"`
	Versions []MockVersion `json:"versions"`
}

type MockRegistry struct {
	tools map[string][]MockVersion
}

func NewMockRegistry(tools []MockTool) (*MockRegistry, error) {
	registry := &MockRegistry{tools: make(map[string][]MockVersion, len(tools))}
	for _, tool := range tools {
		kind := ToolKind(strings.TrimSpace(string(tool.Kind)))
		name := strings.TrimSpace(tool.Name)
		if !kind.Valid() {
			return nil, fmt.Errorf("mock tool %q has invalid kind %q", name, kind)
		}
		if name == "" {
			return nil, fmt.Errorf("mock tool name is required")
		}
		if len(tool.Versions) == 0 {
			return nil, fmt.Errorf("mock tool %s/%s has no versions", kind, name)
		}
		seen := make(map[string]bool, len(tool.Versions))
		versions := make([]MockVersion, 0, len(tool.Versions))
		for _, version := range tool.Versions {
			version.Version = strings.TrimSpace(version.Version)
			if version.Version == "" {
				return nil, fmt.Errorf("mock tool %s/%s has a version without a number", kind, name)
			}
			if seen[version.Version] {
				return nil, fmt.Errorf("mock tool %s/%s repeats version %s", kind, name, version.Version)
			}
			seen[version.Version] = true
			if len(version.Scenarios) == 0 {
				return nil, fmt.Errorf("mock tool %s/%s@%s has no scenarios", kind, name, version.Version)
			}
			for scenario, result := range version.Scenarios {
				if strings.TrimSpace(scenario) == "" {
					return nil, fmt.Errorf("mock tool %s/%s@%s has an empty scenario", kind, name, version.Version)
				}
				if !result.Valid() {
					return nil, fmt.Errorf("mock scenario %q has invalid result %q", scenario, result)
				}
			}
			versions = append(versions, version)
		}
		registry.tools[mockKey(kind, name)] = versions
	}
	return registry, nil
}

func mockKey(kind ToolKind, name string) string {
	return string(kind) + "/" + name
}

func (m *MockRegistry) Invoke(_ context.Context, req MockRequest) (MockResponse, error) {
	versions, ok := m.tools[mockKey(req.ToolKind, strings.TrimSpace(req.ToolName))]
	if !ok {
		return MockResponse{}, invalidf("no mock tool %s/%s", req.ToolKind, req.ToolName)
	}
	version := strings.TrimSpace(req.ToolVersion)
	if version == "" {
		version = versions[len(versions)-1].Version
	}
	var selected *MockVersion
	for i := range versions {
		if versions[i].Version == version {
			selected = &versions[i]
			break
		}
	}
	if selected == nil {
		return MockResponse{}, invalidf("mock tool %s/%s does not have version %s", req.ToolKind, req.ToolName, version)
	}
	scenario := strings.TrimSpace(req.Scenario)
	if scenario == "" {
		scenario = "ok"
	}
	result, ok := selected.Scenarios[scenario]
	if !ok {
		return MockResponse{}, invalidf("mock tool %s/%s@%s does not have scenario %q", req.ToolKind, req.ToolName, version, scenario)
	}
	return MockResponse{
		Mock:        true,
		ToolKind:    req.ToolKind,
		ToolName:    req.ToolName,
		ToolVersion: version,
		Scenario:    scenario,
		Result:      result,
		Message:     fmt.Sprintf("local mock %s/%s@%s scenario %s returned %s", req.ToolKind, req.ToolName, version, scenario, result),
	}, nil
}

func DefaultMockTools() []MockTool {
	scenarios := map[string]CallResult{
		"ok":           ResultSuccess,
		"fail":         ResultFailure,
		"timeout":      ResultTimeout,
		"rate_limited": ResultRateLimited,
	}
	return []MockTool{
		{
			Kind: ToolKindBuiltin,
			Name: "summarize",
			Versions: []MockVersion{
				{Version: "1.0.0", Scenarios: cloneScenarios(scenarios)},
				{Version: "1.1.0", Scenarios: cloneScenarios(scenarios)},
			},
		},
		{
			Kind: ToolKindExternal,
			Name: "web_search",
			Versions: []MockVersion{
				{Version: "2.0.0", Scenarios: cloneScenarios(scenarios)},
				{Version: "2.1.0", Scenarios: cloneScenarios(scenarios)},
			},
		},
		{
			Kind: ToolKindExternal,
			Name: "translate",
			Versions: []MockVersion{
				{Version: "1.2.0", Scenarios: cloneScenarios(scenarios)},
			},
		},
		{
			Kind: ToolKindCompensation,
			Name: "retry_call",
			Versions: []MockVersion{
				{Version: "1.0.0", Scenarios: cloneScenarios(scenarios)},
			},
		},
	}
}

func cloneScenarios(src map[string]CallResult) map[string]CallResult {
	dst := make(map[string]CallResult, len(src))
	for key, value := range src {
		dst[key] = value
	}
	return dst
}

// HTTPMockClient lets the billing service consume the same local mock through
// its HTTP endpoint when a separate mock process is preferred.
type HTTPMockClient struct {
	BaseURL string
	Client  *http.Client
}

// ServeMockInvoke exposes the local mock registry over HTTP.
func ServeMockInvoke(registry *MockRegistry, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req MockRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "invalid mock request: "+err.Error(), http.StatusBadRequest)
		return
	}
	response, err := registry.Invoke(r.Context(), req)
	if err != nil {
		status := http.StatusInternalServerError
		var validation *ValidationError
		if errors.As(err, &validation) {
			status = http.StatusBadRequest
		}
		http.Error(w, err.Error(), status)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (c *HTTPMockClient) Invoke(ctx context.Context, req MockRequest) (MockResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return MockResponse{}, err
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(c.BaseURL, "/")+"/mock/v1/invoke", bytes.NewReader(body))
	if err != nil {
		return MockResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return MockResponse{}, fmt.Errorf("invoke local mock: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return MockResponse{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return MockResponse{}, fmt.Errorf("local mock returned %s: %s", resp.Status, strings.TrimSpace(string(responseBody)))
	}
	var mockResponse MockResponse
	if err := json.Unmarshal(responseBody, &mockResponse); err != nil {
		return MockResponse{}, fmt.Errorf("decode local mock response: %w", err)
	}
	return mockResponse, nil
}
