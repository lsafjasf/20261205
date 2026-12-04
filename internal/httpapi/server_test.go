package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"retirementcalendar/internal/domain"
	"retirementcalendar/internal/service"
	"retirementcalendar/internal/store"
)

type apiProber struct{}

func (apiProber) Probe(_ context.Context, modelID string) (domain.ProbeResult, error) {
	capabilities := map[string][]string{
		"next-llm-2":   {"text.generate", "json.mode", "streaming"},
		"next-agent-3": {"text.generate", "tool.call"},
		"next-embed-2": {"embeddings", "rerank"},
	}
	caps, ok := capabilities[modelID]
	if !ok {
		return domain.ProbeResult{ModelID: modelID, Status: "unknown", Source: "local-mock"}, nil
	}
	return domain.ProbeResult{
		ModelID:      modelID,
		Status:       "ok",
		Capabilities: caps,
		Source:       "local-mock",
	}, nil
}

func newAPIServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	storage := store.New(t.TempDir())
	fixed := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	svc, err := service.NewWithClock(storage, apiProber{}, func() time.Time { return fixed })
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(svc)), svc
}

func TestPageAndGapAPI(t *testing.T) {
	server, _ := newAPIServer(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("page status = %d", response.StatusCode)
	}
	var page bytes.Buffer
	if _, err := page.ReadFrom(response.Body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "模型退役日历") {
		t.Fatal("page does not contain calendar title")
	}

	response, err = http.Get(server.URL + "/api/gaps?as_of=2027-03-01")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var report domain.GapReport
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.Summary.Total != 6 || report.Summary.Unmigrated != 3 {
		t.Fatalf("summary = %+v", report.Summary)
	}
}

func TestMockEndpointAndBlockedMigration(t *testing.T) {
	server, _ := newAPIServer(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/mock/probe?model=next-agent-3")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var probeResult domain.ProbeResult
	if err := json.NewDecoder(response.Body).Decode(&probeResult); err != nil {
		t.Fatal(err)
	}
	if probeResult.Source != "local-mock" || probeResult.Status != "ok" {
		t.Fatalf("probe result = %+v", probeResult)
	}

	body := `{"name":"tool migration","from_model_id":"legacy-tool-1","to_model_id":"next-agent-3","dependency_ids":["crm-tool"]}`
	response, err = http.Post(server.URL+"/api/batches", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var batch domain.Batch
	if err := json.NewDecoder(response.Body).Decode(&batch); err != nil {
		t.Fatal(err)
	}
	response, err = http.Post(server.URL+"/api/batches/"+batch.ID+"/start", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("unknown capability start status = %d", response.StatusCode)
	}
}
