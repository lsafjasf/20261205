package server_test

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"imageannotation/internal/domain"
	"imageannotation/internal/mock"
	"imageannotation/internal/server"
	"imageannotation/internal/service"
	"imageannotation/internal/store"
	"imageannotation/internal/webui"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	svc := service.New(st, mock.NewCatalog())
	handler, err := server.New(svc, webui.FS(), log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts
}

func request(t *testing.T, client *http.Client, method, url string, body any, target any) int {
	t.Helper()
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, payload)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	if target != nil && response.StatusCode < 300 {
		if err := json.NewDecoder(response.Body).Decode(target); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return response.StatusCode
}

func TestAnnotationPageAndAssetsAreServed(t *testing.T) {
	ts := newTestServer(t)
	response, err := ts.Client().Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("get index: %v", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", response.StatusCode)
	}
	if !strings.Contains(string(body), "图像理解校准台") ||
		!strings.Contains(string(body), "/assets/app.js") {
		t.Fatalf("index does not look like the annotation page: %s", body[:min(len(body), 200)])
	}
	if response.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("missing CSP header")
	}
	if code := request(t, ts.Client(), http.MethodGet, ts.URL+"/assets/app.js", nil, nil); code != http.StatusOK {
		t.Fatalf("asset status = %d", code)
	}
	if code := request(t, ts.Client(), http.MethodGet, ts.URL+"/missing", nil, nil); code != http.StatusNotFound {
		t.Fatalf("missing route status = %d", code)
	}
}

func TestServiceRegistryListsAnnotationPageAndChecks(t *testing.T) {
	ts := newTestServer(t)
	var registry struct {
		Status   string `json:"status"`
		Services []struct {
			ID     string `json:"id"`
			Path   string `json:"path"`
			Status string `json:"status"`
		} `json:"services"`
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"checks"`
		Storage struct {
			Files []struct {
				ValidJSON bool `json:"validJson"`
			} `json:"files"`
		} `json:"storage"`
	}
	if code := request(t, ts.Client(), http.MethodGet, ts.URL+"/api/services", nil, &registry); code != http.StatusOK {
		t.Fatalf("registry status = %d", code)
	}
	if registry.Status != "ok" {
		t.Fatalf("registry status = %q", registry.Status)
	}
	var annotationListed bool
	for _, entry := range registry.Services {
		if entry.Status != "ok" {
			t.Fatalf("service %s status = %q", entry.ID, entry.Status)
		}
		if entry.ID == "annotation_page" && entry.Path == "/" {
			annotationListed = true
		}
	}
	if !annotationListed {
		t.Fatal("annotation page is not listed in the service registry")
	}
	if len(registry.Checks) != 4 || len(registry.Storage.Files) != 3 {
		t.Fatalf("unexpected verification payload: %#v", registry)
	}
	for _, check := range registry.Checks {
		if check.Status != "ok" {
			t.Fatalf("check %s = %s", check.Name, check.Status)
		}
	}
}

func TestOriginalImageKeepsPixelCoordinateSpace(t *testing.T) {
	ts := newTestServer(t)
	for _, version := range []string{"v1", "v2"} {
		response, err := ts.Client().Get(ts.URL + "/api/images/harbor/versions/" + version + "/image")
		if err != nil {
			t.Fatalf("get %s image: %v", version, err)
		}
		config, _, err := image.DecodeConfig(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatalf("decode %s image: %v", version, err)
		}
		if config.Width != 1600 || config.Height != 1000 {
			t.Fatalf("%s image = %d×%d", version, config.Width, config.Height)
		}
	}
}

func TestHTTPManualConfirmationSurvivesRecognition(t *testing.T) {
	ts := newTestServer(t)
	var workspace domain.Workspace
	if code := request(t, ts.Client(), http.MethodGet, ts.URL+"/api/images/harbor", nil, &workspace); code != http.StatusOK {
		t.Fatalf("workspace status = %d", code)
	}
	text := "人工确认网页提交"
	code := request(t, ts.Client(), http.MethodPatch, ts.URL+"/api/images/harbor/regions/sun", map[string]any{
		"baseVersion": "v1", "action": "confirm", "text": text,
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("confirm status = %d", code)
	}
	var recognized domain.OperationResult
	code = request(t, ts.Client(), http.MethodPost, ts.URL+"/api/images/harbor/recognize",
		map[string]any{"baseVersion": "v1"}, &recognized)
	if code != http.StatusOK {
		t.Fatalf("recognize status = %d", code)
	}
	if recognized.Workspace.Recognition.PreservedManual != 1 {
		t.Fatalf("preserved manual = %d", recognized.Workspace.Recognition.PreservedManual)
	}
	for _, region := range recognized.Workspace.Regions {
		if region.ID == "sun" {
			if region.Status != domain.StatusConfirmed || region.Text != text {
				t.Fatalf("confirmed region overwritten: %#v", region)
			}
			return
		}
	}
	t.Fatal("sun region missing")
}

func TestStaleRegionReferenceReturnsConflict(t *testing.T) {
	ts := newTestServer(t)
	var switched domain.OperationResult
	code := request(t, ts.Client(), http.MethodPost, ts.URL+"/api/images/harbor/version", map[string]any{
		"baseVersion": "v1", "version": "v2",
	}, &switched)
	if code != http.StatusOK {
		t.Fatalf("switch version status = %d", code)
	}
	if switched.Workspace.Image.Version != "v2" {
		t.Fatalf("version = %q", switched.Workspace.Image.Version)
	}

	var errorBody struct {
		Error struct {
			Code           string `json:"code"`
			CurrentVersion string `json:"currentVersion"`
		} `json:"error"`
	}
	response, err := ts.Client().Do(jsonRequest(t, http.MethodPatch,
		ts.URL+"/api/images/harbor/regions/sun",
		map[string]any{"baseVersion": "v1", "action": "confirm", "text": "旧页面"}))
	if err != nil {
		t.Fatalf("stale request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("stale status = %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&errorBody); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if errorBody.Error.Code != "stale_region_reference" || errorBody.Error.CurrentVersion != "v2" {
		t.Fatalf("unexpected error: %#v", errorBody)
	}
}

func TestHealthAndLiveness(t *testing.T) {
	ts := newTestServer(t)
	if code := request(t, ts.Client(), http.MethodGet, ts.URL+"/api/health", nil, nil); code != http.StatusOK {
		t.Fatalf("health status = %d", code)
	}
	response, err := ts.Client().Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("liveness: %v", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || string(body) != "ok\n" {
		t.Fatalf("liveness = %d %q", response.StatusCode, body)
	}
}

func jsonRequest(t *testing.T, method, url string, body any) *http.Request {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req
}
