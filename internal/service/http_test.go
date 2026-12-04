package service

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPEndToEndAuthorizationFlow(t *testing.T) {
	svc := newTestService(t)
	server := httptest.NewServer(svc.Handler())
	defer server.Close()

	ctx := t.Context()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		server.URL+"/api/features/insight-briefing/tutorial/complete", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("complete tutorial: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tutorial complete status = %d", resp.StatusCode)
	}

	req, _ = http.NewRequestWithContext(ctx, http.MethodPost,
		server.URL+"/api/invoke/data.contacts", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("invoke without grant: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 before grant, got %d", resp.StatusCode)
	}
	var denied map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&denied); err != nil {
		t.Fatalf("decode denial: %v", err)
	}
	resp.Body.Close()
	if denied["tutorialDone"] != true {
		t.Fatalf("denial should report tutorialDone=true, got %v", denied)
	}

	body := bytes.NewBufferString(`{"reason":"http opt-in"}`)
	req, _ = http.NewRequestWithContext(ctx, http.MethodPost,
		server.URL+"/api/authorizations/data.contacts/grant", body)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("grant status = %d", resp.StatusCode)
	}

	req, _ = http.NewRequestWithContext(ctx, http.MethodPost,
		server.URL+"/api/invoke/data.contacts", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("invoke after grant: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after grant, got %d", resp.StatusCode)
	}

	req, _ = http.NewRequestWithContext(ctx, http.MethodPost,
		server.URL+"/api/authorizations/data.contacts/revoke", bytes.NewBufferString(`{}`))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	resp.Body.Close()

	req, _ = http.NewRequestWithContext(ctx, http.MethodPost,
		server.URL+"/api/invoke/data.contacts", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("invoke after revoke: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 after revoke, got %d", resp.StatusCode)
	}
}

func TestHTTPExplanationPageRenders(t *testing.T) {
	svc := newTestService(t)
	server := httptest.NewServer(svc.Handler())
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/features/insight-briefing/explanation/page")
	if err != nil {
		t.Fatalf("get page: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK ||
		!strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("unexpected response: status=%d type=%s",
			resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	respMD, err := http.Get(server.URL + "/api/features/insight-briefing/explanation/page?format=markdown")
	if err != nil {
		t.Fatalf("get markdown: %v", err)
	}
	defer respMD.Body.Close()
	if respMD.StatusCode != http.StatusOK {
		t.Fatalf("markdown status = %d", respMD.StatusCode)
	}
}
