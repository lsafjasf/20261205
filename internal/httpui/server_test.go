package httpui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sloagent/internal/slo"
)

func testDeps() (*slo.Collector, []slo.Threshold, slo.Protection) {
	threshold := slo.Threshold{
		FeatureType: "chat", ContextBucket: "small", Percentile: 95, TotalP95Ms: 160,
		Stages: []slo.StageTarget{
			{Stage: slo.StageQueue, TargetP95Ms: 30},
			{Stage: slo.StageInference, TargetP95Ms: 90},
			{Stage: slo.StageStream, TargetP95Ms: 40},
		},
	}
	protection := slo.Protection{MinSamples: 5, WindowSampleLimit: 60, WindowDurationSeconds: 120}
	return slo.NewCollector(protection, []slo.Threshold{threshold}), []slo.Threshold{threshold}, protection
}

func TestThresholdPageRenders(t *testing.T) {
	collector, thresholds, protection := testDeps()
	server := NewServer(collector, thresholds, protection)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	server.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"保护阈值页", "chat/small", "禁止自动降级"} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}

func TestJSONEndpoints(t *testing.T) {
	collector, thresholds, protection := testDeps()
	server := NewServer(collector, thresholds, protection)
	handler := server.Routes()

	for _, path := range []string{"/api/thresholds", "/api/protection", "/api/windows", "/api/records", "/healthz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
	}
}
