package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"content.safety/simulator/internal/httpapi"
	"content.safety/simulator/internal/mock"
	"content.safety/simulator/internal/model"
	"content.safety/simulator/internal/policy"
	"content.safety/simulator/internal/samples"
	"content.safety/simulator/internal/simulator"
	"content.safety/simulator/internal/snapshot"
)

type testAPI struct {
	handler http.Handler
	runID   string
	run     *model.Snapshot
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	store, err := snapshot.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service, err := simulator.NewService(samples.Fixed, mock.NewClassifier(), policy.Old, policy.New, store)
	if err != nil {
		t.Fatal(err)
	}
	server := httpapi.NewServer(service, samples.Fixed, policy.Old, policy.New, httpapi.Assets())
	return &testAPI{handler: server.Handler()}
}

func (api *testAPI) createRun(t *testing.T) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/simulations", strings.NewReader("{}"))
	recorder := httptest.NewRecorder()
	api.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create run status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &api.run); err != nil {
		t.Fatal(err)
	}
	api.runID = api.run.ID
}

func (api *testAPI) request(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	api.handler.ServeHTTP(recorder, request)
	return recorder
}

func TestDiffAPIAndPage(t *testing.T) {
	api := newTestAPI(t)
	api.createRun(t)

	recorder := api.request(t, http.MethodGet, "/api/simulations/"+api.runID+"/diff", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("diff status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var diff httpapi.DiffResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &diff); err != nil {
		t.Fatal(err)
	}
	if len(diff.NewlyBlocked) != 2 || len(diff.Unblocked) != 3 || len(diff.ClassificationChanges) != 5 {
		t.Fatalf("group sizes = %d/%d/%d, want 2/3/5",
			len(diff.NewlyBlocked), len(diff.Unblocked), len(diff.ClassificationChanges))
	}
	if len(diff.HighRisk) != 5 {
		t.Fatalf("high risk items = %d, want 5", len(diff.HighRisk))
	}

	page := api.request(t, http.MethodGet, "/simulations/"+api.runID, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("diff page status = %d", page.Code)
	}
	if contentType := page.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
		t.Fatalf("diff page content type = %q", contentType)
	}
	if body := page.Body.String(); !strings.Contains(body, "策略差异报告") {
		t.Fatal("diff page does not contain its title")
	}

	asset := api.request(t, http.MethodGet, "/static/styles.css", nil)
	if asset.Code != http.StatusOK || !strings.Contains(asset.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("stylesheet response = %d %q", asset.Code, asset.Header().Get("Content-Type"))
	}
}

func TestHTTPReleaseGate(t *testing.T) {
	api := newTestAPI(t)
	api.createRun(t)

	recorder := api.request(t, http.MethodPost, "/api/simulations/"+api.runID+"/release", map[string]string{})
	if recorder.Code != http.StatusConflict {
		t.Fatalf("release before review status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var gateError struct {
		Code    string `json:"code"`
		Details struct {
			Unreviewed []string `json:"unreviewedSampleIds"`
		} `json:"details"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &gateError); err != nil {
		t.Fatal(err)
	}
	if gateError.Code != "high_risk_review_required" || len(gateError.Details.Unreviewed) != 5 {
		t.Fatalf("gate error = %+v", gateError)
	}

	for _, sampleID := range gateError.Details.Unreviewed {
		recorder = api.request(t, http.MethodPost, "/api/simulations/"+api.runID+"/reviews", map[string]string{
			"sampleId": sampleID,
			"reviewer": "qa-reviewer",
			"note":     "已在差异接口查看",
		})
		if recorder.Code != http.StatusOK {
			t.Fatalf("review %s status = %d, body = %s", sampleID, recorder.Code, recorder.Body.String())
		}
	}

	recorder = api.request(t, http.MethodPost, "/api/simulations/"+api.runID+"/release", map[string]string{
		"releasedBy": "qa-lead",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("release status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var release struct {
		Status  string             `json:"status"`
		Release model.ReleaseState `json:"release"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &release); err != nil {
		t.Fatal(err)
	}
	if release.Status != "released" || release.Release.ReleasedBy != "qa-lead" {
		t.Fatalf("release response = %+v", release)
	}

	recorder = api.request(t, http.MethodGet, "/api/simulations/not-a-run/diff", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing snapshot status = %d, want 404", recorder.Code)
	}
}
