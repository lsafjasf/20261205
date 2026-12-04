package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lsafjasf/unit-econ/internal/service"
	"github.com/lsafjasf/unit-econ/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st)
	if err := svc.SeedMockLedger(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnsureSnapshot(); err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(svc)), svc
}

func TestHealthAndLatestResult(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	res, err := http.Get(server.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("health status %d", res.StatusCode)
	}

	res, err = http.Get(server.URL + "/api/v1/results/latest")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var payload map[string]any
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["verified"] != true {
		t.Fatalf("latest result must be verified: %v", payload)
	}
}

func TestZeroCostWithoutVoucherRejected(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	body := `{"event_id":"evt-001","token_cents":0,"tool_cents":0,"cache_cents":0}`
	res, err := http.Post(server.URL+"/api/v1/costs", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", res.StatusCode)
	}
}

func TestLateCostCreatesNewSnapshotVersion(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	voucherBody := `{"id":"v-real","event_id":"evt-001","kind":"cache","issued_by":"vendor","document_no":"D1","evidence":"x"}`
	res, err := http.Post(server.URL+"/api/v1/vouchers", "application/json", strings.NewReader(voucherBody))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	costBody := `{"event_id":"evt-001","token_cents":123,"tool_cents":5,"cache_cents":0,"voucher_ids":["v-real"]}`
	res, err = http.Post(server.URL+"/api/v1/costs", "application/json", strings.NewReader(costBody))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", res.StatusCode)
	}
	var report map[string]any
	if err := json.NewDecoder(res.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report["late"] != true || report["new_snapshot_version"].(float64) != 2 {
		t.Fatalf("late snapshot not created: %v", report)
	}

	res, err = http.Get(server.URL + "/api/v1/verify/1")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var verify map[string]any
	if err := json.NewDecoder(res.Body).Decode(&verify); err != nil {
		t.Fatal(err)
	}
	if verify["verified"] != true {
		t.Fatal("original snapshot must still verify")
	}
}

func TestDashboardServed(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	res, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("dashboard not served: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}
