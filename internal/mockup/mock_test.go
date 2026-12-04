package mockup_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"healthpage/internal/mockup"
	"healthpage/internal/probe"
)

func startMock(t *testing.T, tl mockup.Timeline) (*mockup.Server, *httptest.Server) {
	t.Helper()
	s := mockup.New(tl)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, ts
}

func TestMockOutageEmitsRateLimitAndStructuralSamples(t *testing.T) {
	s, ts := startMock(t, mockup.FastTimeline())
	s.SetOverride(mockup.PhaseOutage)

	p := probe.New(probe.Config{URL: ts.URL + "/v1/chat/completions", Timeout: 2 * time.Second})
	kinds := map[probe.Kind]int{}
	statuses := map[int]int{}
	for i := int64(1); i <= 8; i++ {
		sample := p.Probe(context.Background(), i)
		kinds[sample.Kind]++
		statuses[sample.StatusCode]++
	}
	if kinds[probe.KindRateLimited] == 0 {
		t.Fatalf("expected 429 rate-limit samples, got kinds=%v statuses=%v", kinds, statuses)
	}
	if kinds[probe.KindStructural] == 0 {
		t.Fatalf("expected structural-error samples, got kinds=%v statuses=%v", kinds, statuses)
	}
	if kinds[probe.KindOK] != 0 {
		t.Fatalf("outage phase must not return OK, got %d", kinds[probe.KindOK])
	}
}

func TestMockRecoveredStreamsValidTTFT(t *testing.T) {
	s, ts := startMock(t, mockup.FastTimeline())
	s.SetOverride(mockup.PhaseRecovered)

	p := probe.New(probe.Config{URL: ts.URL + "/v1/chat/completions", Timeout: 3 * time.Second})
	sample := p.Probe(context.Background(), 1)
	if sample.Kind != probe.KindOK {
		t.Fatalf("recovered sample kind=%q detail=%s", sample.Kind, sample.Detail)
	}
	if sample.TTFTMS <= 0 || sample.TTFTMS > 2000 {
		t.Fatalf("unexpected TTFT: %.1fms", sample.TTFTMS)
	}
}

func TestMockTimelinePhasesAdvance(t *testing.T) {
	s, _ := startMock(t, mockup.Timeline{Baseline: 120 * time.Millisecond, Outage: 200 * time.Millisecond})
	if got := s.CurrentPhase(); got != mockup.PhaseBaseline {
		t.Fatalf("initial phase = %q, want baseline", got)
	}
	time.Sleep(160 * time.Millisecond)
	if got := s.CurrentPhase(); got != mockup.PhaseOutage {
		t.Fatalf("mid phase = %q, want outage", got)
	}
	time.Sleep(260 * time.Millisecond)
	if got := s.CurrentPhase(); got != mockup.PhaseRecovered {
		t.Fatalf("late phase = %q, want recovered", got)
	}
	st := s.State()
	if st.Phase != "recovered" || st.Mode != "auto" {
		t.Fatalf("unexpected state: %+v", st)
	}
}

func TestMockStableEndpointAlwaysHealthy(t *testing.T) {
	s, ts := startMock(t, mockup.DefaultTimeline())
	s.SetOverride(mockup.PhaseOutage) // 即使候选端点故障，稳定基线仍健康

	resp, err := http.Post(ts.URL+"/stable/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"mock-stable"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stable status = %d", resp.StatusCode)
	}
	p := probe.New(probe.Config{URL: ts.URL + "/stable/v1/chat/completions", Timeout: 2 * time.Second})
	sample := p.Probe(context.Background(), 1)
	if sample.Kind != probe.KindOK {
		t.Fatalf("stable kind=%q detail=%s", sample.Kind, sample.Detail)
	}
}
