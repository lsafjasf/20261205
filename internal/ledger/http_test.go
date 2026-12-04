package ledger

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func setupHTTPTest(t *testing.T) (*Server, *Ledger, *DeliveryRouter) {
	t.Helper()
	store, dir := newTestLedger(t)
	router, err := NewDeliveryRouter(dir)
	if err != nil {
		t.Fatalf("create delivery router: %v", err)
	}
	return NewServer(store, router), store, router
}

func serveJSON(t *testing.T, handler http.Handler, method, target string, payload any, headers ...map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		body = bytes.NewReader(data)
	}
	request := httptest.NewRequest(method, target, body)
	request.Header.Set("Content-Type", "application/json")
	var headerMap map[string]string
	if len(headers) > 0 {
		headerMap = headers[0]
	}
	for key, value := range headerMap {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeJSONResponse[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response %d: %v; body=%s", recorder.Code, err, recorder.Body.String())
	}
	return value
}

func TestOccupancyPageReadsThroughAPI(t *testing.T) {
	server, _, _ := setupHTTPTest(t)
	recorder := serveJSON(t, server.Handler(), http.MethodGet, "/occupancy", nil, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("page status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
		t.Fatalf("content type = %q", contentType)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "并发占用页") || !strings.Contains(body, "/api/v1/occupancy") {
		t.Fatal("occupancy page does not expose expected API-driven UI")
	}

	recorder = serveJSON(t, server.Handler(), http.MethodGet, "/api/v1/occupancy", nil, map[string]string{
		"Authorization": "Bearer viewer-token",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("viewer occupancy status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	report := decodeJSONResponse[OccupancyReport](t, recorder)
	if report.GeneratedAt.IsZero() {
		t.Fatal("occupancy report missing generated_at")
	}

	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations", map[string]any{
		"account_id": "acct",
		"amount":     1000,
	}, map[string]string{"X-Principal-ID": "occupancy-viewer"})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer create reservation status = %d, want 403", recorder.Code)
	}

	recorder = serveJSON(t, server.Handler(), http.MethodGet, "/api/v1/occupancy", nil, map[string]string{
		"X-Principal-ID": "unknown-principal",
	})
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unknown principal status = %d, want 401", recorder.Code)
	}
}

func TestHTTPReservationSettlementDeliveryAndOccupancyFlow(t *testing.T) {
	server, _, router := setupHTTPTest(t)
	recorder := serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/accounts", map[string]any{
		"id":           "acct-http",
		"credit_limit": 100_000,
	})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create account status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations", map[string]any{
		"account_id":      "acct-http",
		"amount":          1_000,
		"source":          map[string]string{"type": "http_request", "id": "req-success-1"},
		"request_id":      "req-success-1",
		"idempotency_key": "http-res-success-1",
		"ttl_seconds":     3600,
	})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create reservation status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	reservation := decodeJSONResponse[Reservation](t, recorder)

	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations/"+reservation.ID+"/settle", map[string]any{
		"outcome":         "success",
		"charge_amount":   900,
		"idempotency_key": "http-settle-success-1",
		"reason":          "HTTP success",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("settle status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	response := decodeJSONResponse[settleResponse](t, recorder)
	if response.Settlement.ChargedAmount != 900 || response.Settlement.ReleasedAmount != 100 {
		t.Fatalf("unexpected settlement: %+v", response.Settlement)
	}
	if len(response.Delivery.Delivered) != 1 || !response.Delivery.Delivered[0].Written {
		t.Fatalf("settlement was not delivered: %+v", response.Delivery)
	}
	if _, err := os.Stat(router.FilePath(OutcomeSuccess)); err != nil {
		t.Fatalf("success JSON file missing: %v", err)
	}

	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations", map[string]any{
		"account_id":      "acct-http",
		"amount":          500,
		"source":          map[string]string{"type": "http_request", "id": "req-active-2"},
		"request_id":      "req-active-2",
		"idempotency_key": "http-res-active-2",
		"ttl_seconds":     3600,
	})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create active reservation status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = serveJSON(t, server.Handler(), http.MethodGet, "/api/v1/occupancy?account_id=acct-http", nil, map[string]string{
		"X-Principal-ID": "occupancy-viewer",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("occupancy status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	report := decodeJSONResponse[OccupancyReport](t, recorder)
	if report.ActiveReservationCount != 1 || report.ActiveReservationAmount != 500 {
		t.Fatalf("active occupancy = count %d amount %d", report.ActiveReservationCount, report.ActiveReservationAmount)
	}
	if len(report.SourceGroups) != 1 || report.SourceGroups[0].Source.ID != "req-active-2" {
		t.Fatalf("source groups = %+v", report.SourceGroups)
	}
}

func TestHTTPPermissionScopedFileDeliveryAndRetry(t *testing.T) {
	server, _, router := setupHTTPTest(t)
	serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/accounts", map[string]any{
		"id": "acct-perm", "credit_limit": 10_000,
	})
	recorder := serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations", map[string]any{
		"account_id": "acct-perm", "amount": 1_000, "idempotency_key": "perm-res-1",
	})
	reservation := decodeJSONResponse[Reservation](t, recorder)

	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations/"+reservation.ID+"/settle", map[string]any{
		"outcome":         "failed",
		"idempotency_key": "perm-failed-settle",
	}, map[string]string{"Authorization": "Bearer operator-token"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("operator settle status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	response := decodeJSONResponse[settleResponse](t, recorder)
	if len(response.Delivery.Skipped) != 1 || response.Delivery.Skipped[0].Permission != PermissionSettlementFailed {
		t.Fatalf("operator failed delivery should be skipped: %+v", response.Delivery)
	}
	if len(router.Records(OutcomeFailed)) != 0 {
		t.Fatal("operator wrote failed.json without outcome permission")
	}

	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations/"+reservation.ID+"/settle", map[string]any{
		"outcome":         "failed",
		"idempotency_key": "perm-failed-settle",
	}, map[string]string{"X-Principal-ID": "finance-admin"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("finance retry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	response = decodeJSONResponse[settleResponse](t, recorder)
	if len(response.Delivery.Delivered) != 1 || response.Delivery.Delivered[0].Duplicate {
		t.Fatalf("finance should write settlement once: %+v", response.Delivery)
	}
	if len(router.Records(OutcomeFailed)) != 1 {
		t.Fatalf("failed records = %d, want 1", len(router.Records(OutcomeFailed)))
	}

	recorder = serveJSON(t, server.Handler(), http.MethodGet, "/api/v1/audit", nil, map[string]string{
		"Authorization": "Bearer viewer-token",
	})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer audit status=%d, want 403", recorder.Code)
	}
	recorder = serveJSON(t, server.Handler(), http.MethodGet, "/api/v1/audit", nil, map[string]string{
		"Authorization": "Bearer auditor-token",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("auditor audit status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestHTTPMockLateBillsAndTimeoutRelease(t *testing.T) {
	server, _, _ := setupHTTPTest(t)
	recorder := serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/mock/late-bills", nil, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("mock status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	mockResponse := decodeJSONResponse[mockLateBillResponse](t, recorder)
	if len(mockResponse.Scenario.Bills) != 2 || !mockResponse.Scenario.Replay.Duplicate {
		t.Fatalf("unexpected mock scenario: %+v", mockResponse.Scenario)
	}
	if len(mockResponse.Delivery.Delivered) != 1 {
		t.Fatalf("mock settlement delivery missing: %+v", mockResponse.Delivery)
	}
	recorder = serveJSON(t, server.Handler(), http.MethodGet, "/api/v1/late-bills", nil, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("list bills status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	billList := decodeJSONResponse[map[string]any](t, recorder)
	if billList["count"].(float64) != 2 {
		t.Fatalf("mock bill count = %v, want 2", billList["count"])
	}

	serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/accounts", map[string]any{
		"id": "acct-timeout", "credit_limit": 10_000,
	})
	expiresAt := time.Now().Add(-time.Minute).Format(time.RFC3339)
	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/reservations", map[string]any{
		"account_id":      "acct-timeout",
		"amount":          2_000,
		"expires_at":      expiresAt,
		"idempotency_key": "http-timeout-res",
	})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("expired reservation status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	timeoutReservation := decodeJSONResponse[Reservation](t, recorder)
	recorder = serveJSON(t, server.Handler(), http.MethodPost, "/api/v1/timeouts/release", nil, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("release status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	release := decodeJSONResponse[releaseTimeoutResponse](t, recorder)
	if release.Count != 1 || release.Released[0].ID != timeoutReservation.ID {
		t.Fatalf("timeout release response = %+v", release)
	}
	recorder = serveJSON(t, server.Handler(), http.MethodGet, "/api/v1/reservations/"+timeoutReservation.ID, nil, nil)
	updated := decodeJSONResponse[Reservation](t, recorder)
	if updated.Status != StatusTimeoutReleased {
		t.Fatalf("status = %s, want timeout_released", updated.Status)
	}
}
