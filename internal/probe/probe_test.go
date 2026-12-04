package probe_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"healthpage/internal/probe"
)

func TestProbeClassifiesOutcomes(t *testing.T) {
	healthySSE := `data: {"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}

data: {"id":"c2","choices":[{"index":0,"delta":{"content":"你好"}}]}

data: [DONE]

`
	brokenJSON := `{"id":"b","choices":[],"note":"empty choices"}`
	brokenSSE := "data: {\"choices\":[{\"delta\":{\"content\":\"broken\n\ndata: [DONE]\n\n"

	cases := []struct {
		name       string
		handler    http.HandlerFunc
		wantKind   probe.Kind
		wantTTFT   bool
		wantStatus int
	}{
		{
			name: "healthy sse with ttft",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(200)
				_, _ = w.Write([]byte(healthySSE))
			},
			wantKind: probe.KindOK, wantTTFT: true, wantStatus: 200,
		},
		{
			name: "rate limited 429",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "2")
				w.WriteHeader(429)
				_, _ = w.Write([]byte(`{"error":{"code":"rate_limit_exceeded"}}`))
			},
			wantKind: probe.KindRateLimited, wantStatus: 429,
		},
		{
			name: "structural empty choices json",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(200)
				_, _ = w.Write([]byte(brokenJSON))
			},
			wantKind: probe.KindStructural, wantStatus: 200,
		},
		{
			name: "structural malformed sse",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(200)
				_, _ = w.Write([]byte(brokenSSE))
			},
			wantKind: probe.KindStructural, wantStatus: 200,
		},
		{
			name: "http 500",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(500)
				_, _ = w.Write([]byte("internal error"))
			},
			wantKind: probe.KindHTTPError, wantStatus: 500,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			p := probe.New(probe.Config{URL: srv.URL, Timeout: 2 * time.Second})
			s := p.Probe(context.Background(), 1)
			if s.Kind != tc.wantKind {
				t.Fatalf("kind = %q, want %q; detail=%s", s.Kind, tc.wantKind, s.Detail)
			}
			if s.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", s.StatusCode, tc.wantStatus)
			}
			if tc.wantTTFT && s.TTFTMS <= 0 {
				t.Fatalf("expected TTFT > 0 for healthy stream, got %v", s.TTFTMS)
			}
		})
	}
}

func TestProbeTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
	}))
	defer srv.Close()
	p := probe.New(probe.Config{URL: srv.URL, Timeout: 80 * time.Millisecond})
	s := p.Probe(context.Background(), 1)
	if s.Kind != probe.KindTimeout {
		t.Fatalf("kind = %q, want timeout; detail=%s", s.Kind, s.Detail)
	}
}

func TestProbeNetworkError(t *testing.T) {
	p := probe.New(probe.Config{URL: "http://127.0.0.1:1", Timeout: 200 * time.Millisecond})
	s := p.Probe(context.Background(), 1)
	if s.Kind != probe.KindNetworkError && s.Kind != probe.KindTimeout {
		t.Fatalf("kind = %q, want network_error/timeout", s.Kind)
	}
}
