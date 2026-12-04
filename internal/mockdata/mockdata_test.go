package mockdata_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"costattribution/internal/domain"
	"costattribution/internal/ingest"
	"costattribution/internal/mockdata"
)

func TestMockEndpointsProvideCallsAndToolFees(t *testing.T) {
	server := httptest.NewServer(mockdata.Handler())
	defer server.Close()

	calls := getArchive(t, server.URL+"/v1/calls")
	tools := getArchive(t, server.URL+"/v1/tool-fees")
	if len(calls.Events) != 12 || len(tools.Events) != 6 {
		t.Fatalf("unexpected sample counts: calls=%d tools=%d", len(calls.Events), len(tools.Events))
	}
	if err := domain.ValidateEvents(append(calls.Events, tools.Events...)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join([]string{calls.Source, tools.Source}, ",")
	if !strings.Contains(joined, "local-mock") {
		t.Fatalf("samples should identify the local mock source: %s", joined)
	}
}

func TestIngestFromMock(t *testing.T) {
	server := httptest.NewServer(mockdata.Handler())
	defer server.Close()

	archive, err := ingest.FromMock(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Events) != 18 {
		t.Fatalf("expected 18 combined samples, got %d", len(archive.Events))
	}
	var hasRetry, hasCache, hasTool bool
	for _, event := range archive.Events {
		hasRetry = hasRetry || event.RetryOf != ""
		hasCache = hasCache || (event.Usage != nil && event.Usage.CacheReadTokens > 0)
		hasTool = hasTool || event.Kind == domain.KindToolCall
	}
	if !hasRetry || !hasCache || !hasTool {
		t.Fatalf("samples should cover retry, cache and tool fees: retry=%v cache=%v tool=%v", hasRetry, hasCache, hasTool)
	}
}

func getArchive(t *testing.T, url string) domain.EventsArchive {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s returned %s", url, resp.Status)
	}
	var archive domain.EventsArchive
	if err := json.NewDecoder(resp.Body).Decode(&archive); err != nil {
		t.Fatal(err)
	}
	return archive
}
