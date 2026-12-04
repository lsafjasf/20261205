package usage

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDashboardDoesNotLeakOtherTenantData(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	caliber := testCaliber("caliber-2026-12", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	events := []Event{
		event("tenant_alpha", "alpha-visible", "chat", "m1", time.Date(2026, 12, 2, 9, 0, 0, 0, loc), 4, 4000, 800, 1000, 20000),
		event("tenant_beta", "beta-secret-event", "code", "m2", time.Date(2026, 12, 2, 10, 0, 0, 0, loc), 9, 9000, 900, 0, 90000),
	}
	late := []Event{
		event("tenant_beta", "beta-secret-late", "summary", "m3", time.Date(2026, 12, 3, 9, 0, 0, 0, loc), 3, 3000, 300, 0, 30000),
	}
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	store := newFixtureStore(t, fixedTime(at), events, late, []CaliberVersion{caliber})
	period := Period{From: "2026-12-01", To: "2026-12-05", Timezone: "Asia/Shanghai"}
	betaExport, err := store.CreateExport(ExportRequest{
		TenantID: "tenant_beta",
		Period:   period,
		Filters:  Filters{Function: "all", Model: "all"},
		Kind:     KindStandard,
	})
	if err != nil {
		t.Fatal(err)
	}
	alphaExport, err := store.CreateExport(ExportRequest{
		TenantID: "tenant_alpha",
		Period:   period,
		Filters:  Filters{Function: "all", Model: "all"},
		Kind:     KindStandard,
	})
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(store, "tenant_alpha", nil)
	server.SetClock(func() time.Time { return at })

	request := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	request.Header.Set("X-Tenant-Id", "tenant_beta")
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, forbidden := range []string{"tenant_beta", "beta-secret-event", "beta-secret-late", betaExport.ID} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("dashboard leaked %q: %s", forbidden, body)
		}
	}
	var dashboard Dashboard
	if err := json.Unmarshal(recorder.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	if dashboard.Tenant.ID != "tenant_alpha" || dashboard.Summary.Calls != 4 {
		t.Fatalf("wrong tenant or totals: tenant=%s calls=%d", dashboard.Tenant.ID, dashboard.Summary.Calls)
	}
	if len(dashboard.Exports) != 1 || dashboard.Exports[0].ID != alphaExport.ID {
		t.Fatalf("expected only alpha export, got %+v", dashboard.Exports)
	}

	crossTenant := httptest.NewRequest(http.MethodGet,
		"/api/exports/"+betaExport.ID+"/download/json", nil)
	crossRecorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(crossRecorder, crossTenant)
	if crossRecorder.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant download should be 404, got %d", crossRecorder.Code)
	}
}

func TestCreateExportEndpointUsesFixedTenant(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	caliber := testCaliber("caliber-2026-12", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	events := []Event{
		event("tenant_alpha", "alpha-1", "chat", "m1", time.Date(2026, 12, 2, 9, 0, 0, 0, loc), 4, 4000, 800, 1000, 20000),
	}
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	store := newFixtureStore(t, fixedTime(at), events, nil, []CaliberVersion{caliber})
	server := NewServer(store, "tenant_alpha", nil)
	server.SetClock(func() time.Time { return at })

	body := `{"from":"2026-12-01","to":"2026-12-05","function":"all","model":"all","kind":"standard"}`
	request := httptest.NewRequest(http.MethodPost, "/api/exports", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("unexpected status %d: %s", recorder.Code, recorder.Body.String())
	}
	var record ExportRecord
	if err := json.Unmarshal(recorder.Body.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record.TenantID != "tenant_alpha" || record.Kind != KindStandard ||
		record.CaliberVersion != caliber.Version || record.GeneratedAt.IsZero() {
		t.Fatalf("unexpected export record: %+v", record)
	}
}
