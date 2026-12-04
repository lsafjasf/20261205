package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hallucination-eval/internal/domain"
)

func testReport() *domain.Report {
	return &domain.Report{
		SchemaVersion: 1,
		GeneratedAt:   "2026-12-05T00:00:00Z",
		Engine:        domain.EngineInfo{Language: "go", Version: "1.24", StdlibOnly: true},
		Model:         domain.ModelInfo{Mode: "local_mock", Provider: "fixture", Calls: 1},
		SampleCount:   1,
		Confidence:    domain.ConfidenceHigh,
		Categories: []domain.CategorySummary{{
			Category: domain.CategoryFactualError,
			Label:    domain.CategoryFactualError.Label(),
			Samples:  1,
			Passes:   1,
		}},
		Judgments: []domain.Judgment{{
			ID:       "s1:factual_error",
			SampleID: "s1",
			Category: domain.CategoryFactualError,
			Label:    domain.CategoryFactualError.Label(),
			Verdict:  domain.VerdictPass,
			Reason:   "ok",
			Evidence: []domain.Evidence{{
				SourceType: "reference",
				SourceID:   "f1",
				Locator:    "reference_facts[f1]",
				Excerpt:    "参考摘录",
			}},
			Confidence: domain.ConfidenceHigh,
		}},
	}
}

func TestEndpoints(t *testing.T) {
	handler, err := New(testReport())
	if err != nil {
		t.Fatalf("New 返回错误: %v", err)
	}
	server := httptest.NewServer(handler.Handler())
	defer server.Close()

	page, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("页面状态码 = %d", page.StatusCode)
	}
	buffer := make([]byte, 4096)
	n, _ := page.Body.Read(buffer)
	if !strings.Contains(string(buffer[:n]), "幻觉评测报告") ||
		!strings.Contains(string(buffer[:n]), "reference_facts[f1]") {
		t.Fatal("页面未渲染报告内容与证据定位")
	}

	api, err := http.Get(server.URL + "/api/report")
	if err != nil {
		t.Fatal(err)
	}
	defer api.Body.Close()
	if api.StatusCode != http.StatusOK ||
		!strings.HasPrefix(api.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("报告接口异常: %d %s", api.StatusCode, api.Header.Get("Content-Type"))
	}
	var report domain.Report
	if err := json.NewDecoder(api.Body).Decode(&report); err != nil {
		t.Fatalf("报告接口 JSON 无效: %v", err)
	}
	if report.SampleCount != 1 {
		t.Fatalf("接口返回样本数异常: %d", report.SampleCount)
	}

	health, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer health.Body.Close()
	if health.StatusCode != http.StatusOK {
		t.Fatalf("健康检查状态码 = %d", health.StatusCode)
	}
}
