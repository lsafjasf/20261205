package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"retirementcalendar/internal/domain"
)

type Prober interface {
	Probe(ctx context.Context, modelID string) (domain.ProbeResult, error)
}

type HTTPProber struct {
	URL    string
	Client *http.Client
}

func NewHTTPProber(endpoint string) *HTTPProber {
	return &HTTPProber{
		URL: endpoint,
		Client: &http.Client{
			Timeout: 3 * time.Second,
		},
	}
}

func (p *HTTPProber) Probe(ctx context.Context, modelID string) (domain.ProbeResult, error) {
	var result domain.ProbeResult
	if p == nil || strings.TrimSpace(p.URL) == "" {
		return result, fmt.Errorf("本地 mock 探测地址未配置")
	}
	endpoint, err := url.Parse(p.URL)
	if err != nil {
		return result, fmt.Errorf("解析探测地址: %w", err)
	}
	query := endpoint.Query()
	query.Set("model", modelID)
	endpoint.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return result, err
	}
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return result, fmt.Errorf("调用本地 mock: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return result, fmt.Errorf("读取本地 mock 响应: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return result, fmt.Errorf("本地 mock 返回 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return result, fmt.Errorf("解析本地 mock 响应: %w", err)
	}
	if result.ProbedAt.IsZero() {
		result.ProbedAt = time.Now().UTC()
	}
	if result.Source == "" {
		result.Source = "local-mock"
	}
	return result, nil
}

type ModelLookup func(id string) (domain.Model, bool)

func MockHandler(lookup ModelLookup) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		modelID := strings.TrimSpace(r.URL.Query().Get("model"))
		if r.Method == http.MethodPost {
			var request struct {
				ModelID string `json:"model_id"`
				Model   string `json:"model"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&request); err != nil && err != io.EOF {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
				return
			}
			if modelID == "" {
				modelID = request.ModelID
			}
			if modelID == "" {
				modelID = request.Model
			}
		}
		result := buildMockResult(modelID, lookup)
		if result.Status != "" && result.LatencyForTest > 0 {
			time.Sleep(time.Duration(result.LatencyForTest) * time.Millisecond)
		}
		writeJSON(w, http.StatusOK, result.ProbeResult)
	}
}

type mockResult struct {
	domain.ProbeResult
	LatencyForTest int
}

func buildMockResult(modelID string, lookup ModelLookup) mockResult {
	now := time.Now().UTC()
	if modelID == "" {
		return mockResult{ProbeResult: domain.ProbeResult{
			Status: "unknown", Source: "local-mock", ProbedAt: now,
		}}
	}
	model, ok := lookup(modelID)
	if !ok {
		return mockResult{ProbeResult: domain.ProbeResult{
			ModelID: modelID, Status: "unknown", Source: "local-mock", ProbedAt: now,
		}}
	}
	status := "ok"
	capabilities := append([]string(nil), model.Capabilities...)
	unknown := []string{}
	latency := 0
	if model.Mock != nil {
		if model.Mock.Status != "" {
			status = model.Mock.Status
		}
		if model.Mock.Capabilities != nil {
			capabilities = append([]string(nil), model.Mock.Capabilities...)
		}
		unknown = append(unknown, model.Mock.UnknownCapabilities...)
		latency = model.Mock.LatencyMS
	}
	return mockResult{
		ProbeResult: domain.ProbeResult{
			ModelID:             model.ID,
			Status:              status,
			Capabilities:        domain.UniqueCapabilities(capabilities),
			UnknownCapabilities: domain.UniqueCapabilities(unknown),
			Source:              "local-mock",
			ProbedAt:            now,
		},
		LatencyForTest: latency,
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
