package billing

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testHTTPAPI(t *testing.T) (*httptest.Server, *Service, string) {
	t.Helper()
	service, _, path := testService(t, standardRules())
	server := httptest.NewServer(NewAPI(service, defaultRegistry(t)))
	t.Cleanup(server.Close)
	return server, service, path
}

func postJSON(t *testing.T, url string, payload any) *http.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func getResponse(t *testing.T, url string) *http.Response {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func decodeBody[T any](t *testing.T, response *http.Response) T {
	t.Helper()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode %s: %v", string(data), err)
	}
	return value
}

func TestHTTPRecordCallAndReadBill(t *testing.T) {
	server, _, _ := testHTTPAPI(t)
	response := postJSON(t, server.URL+"/api/calls", map[string]any{
		"account_id":   "acct-1",
		"request_id":   "http-req-1",
		"tool_kind":    "builtin",
		"tool_name":    "summarize",
		"tool_version": "1.0.0",
		"scenario":     "ok",
		"called_at":    "2026-12-05T10:00:00Z",
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", response.StatusCode)
	}
	record := decodeBody[CallRecord](t, response)
	if record.NetFen != 120 || record.Call.ToolVersion != "1.0.0" {
		t.Fatalf("record = %+v", record)
	}

	billResponse := getResponse(t, server.URL+"/api/bills?account_id=acct-1&tool_version=1.0.0")
	if billResponse.StatusCode != http.StatusOK {
		t.Fatalf("bill status = %d", billResponse.StatusCode)
	}
	bill := decodeBody[Bill](t, billResponse)
	if bill.Calls != 1 || bill.NetFen != 120 {
		t.Fatalf("bill = %+v", bill)
	}
	if len(bill.Entries) == 0 || bill.Entries[0].ToolVersion != "1.0.0" {
		t.Fatalf("entries = %+v", bill.Entries)
	}
	if bill.Entries[0].PriceRuleID == "" || bill.Entries[0].PriceRuleFrom == nil {
		t.Fatalf("price rule period missing from bill trace: %+v", bill.Entries[0])
	}
}

func TestHTTPFailureReversalAndBillPage(t *testing.T) {
	server, _, _ := testHTTPAPI(t)
	response := postJSON(t, server.URL+"/api/calls", map[string]any{
		"account_id": "acct-1", "request_id": "http-fail-1",
		"tool_kind": "external", "tool_name": "web_search",
		"tool_version": "2.0.0", "scenario": "fail",
		"called_at": "2026-12-05T10:00:00Z",
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d body", response.StatusCode)
	}
	record := decodeBody[CallRecord](t, response)
	if record.Reversal == nil || record.NetFen != 0 {
		t.Fatalf("record = %+v", record)
	}
	page := getResponse(t, server.URL+"/bills?account_id=acct-1")
	if page.StatusCode != http.StatusOK {
		t.Fatalf("page status = %d", page.StatusCode)
	}
	html, err := io.ReadAll(page.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, want := range []string{"工具调用账单", "失败冲正", "web_search", "2.0.0", "failure_reversal", "¥0.00"} {
		if !strings.Contains(text, want) {
			t.Fatalf("bill page missing %q", want)
		}
	}
}

func TestHTTPManualAdjustmentAndMockEndpoint(t *testing.T) {
	server, _, _ := testHTTPAPI(t)
	response := postJSON(t, server.URL+"/api/adjustments", map[string]any{
		"account_id": "acct-1", "amount_fen": -50,
		"reason": "manual correction", "operator": "ops-alice",
		"reference": "ticket-9", "tool_version": "1.0.0",
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("adjustment status = %d", response.StatusCode)
	}
	adjustment := decodeBody[Adjustment](t, response)
	if adjustment.Source.Operator != "ops-alice" || adjustment.Source.Type != SourceManualAdjustment {
		t.Fatalf("adjustment = %+v", adjustment)
	}

	bill := decodeBody[Bill](t, getResponse(t, server.URL+"/api/bills?account_id=acct-1&tool_version=1.0.0"))
	if bill.AdjustedFen != -50 || bill.NetFen != -50 {
		t.Fatalf("bill = %+v", bill)
	}

	mockResponse := postJSON(t, server.URL+"/mock/v1/invoke", map[string]any{
		"tool_kind": "retry_compensation", "tool_name": "retry_call", "scenario": "timeout",
	})
	if mockResponse.StatusCode != http.StatusOK {
		t.Fatalf("mock status = %d", mockResponse.StatusCode)
	}
	mock := decodeBody[MockResponse](t, mockResponse)
	if !mock.Mock || mock.Result != ResultTimeout || mock.ToolVersion != "1.0.0" {
		t.Fatalf("mock = %+v", mock)
	}
}

func TestHTTPFuturePriceRuleTakesEffectByPeriod(t *testing.T) {
	server, _, _ := testHTTPAPI(t)
	response := postJSON(t, server.URL+"/api/price-rules", map[string]any{
		"tool_kind": "builtin", "tool_name": "summarize", "tool_version": "1.0.0",
		"currency": "CNY", "effective_from": "2027-01-01T00:00:00Z",
		"result_prices_fen": map[string]int64{"success": 80, "failure": 0, "timeout": 20},
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("price rule status = %d", response.StatusCode)
	}
	before := decodeBody[CallRecord](t, postJSON(t, server.URL+"/api/calls", map[string]any{
		"account_id": "acct-1", "request_id": "price-before",
		"tool_kind": "builtin", "tool_name": "summarize", "tool_version": "1.0.0",
		"scenario": "ok", "called_at": "2026-12-05T10:00:00Z",
	}))
	after := decodeBody[CallRecord](t, postJSON(t, server.URL+"/api/calls", map[string]any{
		"account_id": "acct-1", "request_id": "price-after",
		"tool_kind": "builtin", "tool_name": "summarize", "tool_version": "1.0.0",
		"scenario": "ok", "called_at": "2027-01-02T10:00:00Z",
	}))
	if before.NetFen != 120 || after.NetFen != 80 {
		t.Fatalf("before=%d after=%d", before.NetFen, after.NetFen)
	}
}

func TestHTTPIdempotentReplayAndValidation(t *testing.T) {
	server, _, _ := testHTTPAPI(t)
	payload := map[string]any{
		"account_id": "acct-1", "request_id": "http-replay",
		"tool_kind": "builtin", "tool_name": "summarize", "tool_version": "1.0.0",
		"scenario": "ok", "called_at": "2026-12-05T10:00:00Z",
	}
	first := postJSON(t, server.URL+"/api/calls", payload)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first status = %d", first.StatusCode)
	}
	second := postJSON(t, server.URL+"/api/calls", payload)
	if second.StatusCode != http.StatusOK {
		t.Fatalf("second status = %d", second.StatusCode)
	}
	replayed := decodeBody[CallRecord](t, second)
	if !replayed.Replayed {
		t.Fatal("response should be marked replayed")
	}

	bad := postJSON(t, server.URL+"/api/calls", map[string]any{"account_id": "acct-1"})
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad request status = %d", bad.StatusCode)
	}
	method := getResponse(t, server.URL+"/api/adjustments")
	if method.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("method status = %d", method.StatusCode)
	}
	missingAccount := getResponse(t, server.URL+"/api/bills")
	if missingAccount.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing account status = %d", missingAccount.StatusCode)
	}
}
