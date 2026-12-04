package mockdata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"audit-export/internal/audit"
)

// SourceTag marks every sample as originating from the local mock.
const SourceTag = "local-mock"

// AnomalySamples returns the curated exception-event correlation samples
// shipped with the local mock.
func AnomalySamples() []audit.AnomalySample {
	return []audit.AnomalySample{
		{
			SampleID: "ANOM-001", Title: "权限拒绝串联模型超时、检索空结果与工具 500",
			TraceID: "chain-req-1002", AnomalyType: "correlated_failure", Severity: "high",
			LinkedEvents: []string{
				"evt-perm-1002-1", "evt-model-1002-1",
				"evt-retr-1002-1", "evt-tool-1002-1",
			},
			SignalKinds: []audit.Kind{audit.KindPermission, audit.KindModel, audit.KindRetrieval, audit.KindTool},
			Note: "同一调用链内权限先拒绝高危删除，随后模型 30s 超时、检索 0 结果且延迟 1.48s、CRM 删除工具返回 500；" +
				"三处事件携带同一 api_key，脱敏后仍可凭 HMAC 哈希关联到同一凭据。",
			Source: SourceTag,
		},
		{
			SampleID: "ANOM-002", Title: "检索慢触发模型重试，链路最终成功",
			TraceID: "chain-req-1003", AnomalyType: "retrieval_latency_retry", Severity: "medium",
			LinkedEvents: []string{"evt-retr-1003-1", "evt-model-1003-1"},
			SignalKinds:  []audit.Kind{audit.KindRetrieval, audit.KindModel},
			Note:         "检索延迟 2.31s 超出阈值，模型调用重试 1 次后成功；属于性能异常而非失败，审计页标记 retrieval_slow。",
			Source:       SourceTag,
		},
		{
			SampleID: "ANOM-003", Title: "提示注入被权限策略拦截，外发工具被拒",
			TraceID: "chain-req-1004", AnomalyType: "prompt_injection_blocked", Severity: "high",
			LinkedEvents: []string{"evt-model-1004-1", "evt-perm-1004-1", "evt-tool-1004-1"},
			SignalKinds:  []audit.Kind{audit.KindModel, audit.KindPermission, audit.KindTool},
			Note: "模型输出包含提示注入与外发地址，权限策略以 content-security-v2 拒绝 http_post（403），工具层记录 blocked，" +
				"随后放行安全的兜底回答，异常在权限层闭环。",
			Source: SourceTag,
		},
	}
}

// LocalProvider serves samples from the in-process mock package. It is
// the default provider for `serve` and unit tests.
type LocalProvider struct{}

// AnomalySamples implements export.SampleProvider.
func (LocalProvider) AnomalySamples(_ context.Context) ([]audit.AnomalySample, error) {
	return AnomalySamples(), nil
}

// SampleEnvelope is the JSON envelope returned by the mock HTTP server.
type SampleEnvelope struct {
	Source  string                `json:"source"`
	Samples []audit.AnomalySample `json:"samples"`
}

// HTTPClient fetches anomaly correlation samples from a local mock
// HTTP server (see NewMockServer / `audit-export mock`).
type HTTPClient struct {
	BaseURL string
	HTTP    *http.Client
}

// NewHTTPClient builds an HTTP sample client with a short timeout.
func NewHTTPClient(baseURL string) *HTTPClient {
	return &HTTPClient{BaseURL: baseURL, HTTP: &http.Client{Timeout: 5 * time.Second}}
}

// AnomalySamples implements export.SampleProvider by GET /mock/anomaly-samples.
func (c *HTTPClient) AnomalySamples(ctx context.Context) ([]audit.AnomalySample, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/mock/anomaly-samples", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch mock anomaly samples: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return nil, fmt.Errorf("mock server status %d: %s", resp.StatusCode, string(body))
	}
	var env SampleEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, fmt.Errorf("decode mock samples: %w", err)
	}
	if len(env.Samples) == 0 {
		return nil, fmt.Errorf("mock returned no anomaly samples")
	}
	return env.Samples, nil
}
