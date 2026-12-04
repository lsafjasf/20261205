package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"costattribution/internal/api"
	"costattribution/internal/domain"
	"costattribution/internal/recompute"
	"costattribution/internal/report"
	"costattribution/internal/store"
	"costattribution/internal/testutil"
)

func writeFixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	st := store.New(dir)
	if err := store.WriteJSON(filepath.Join(dir, store.PricesFile), testutil.PriceCatalog()); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(dir, store.BudgetsFile), domain.BudgetArchive{
		SchemaVersion: 1, Budgets: testutil.Budgets(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(dir, store.RulesFile), domain.RuleArchive{
		SchemaVersion: 1, Rules: testutil.Rules(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(dir, store.AdjustmentsFile), domain.AdjustmentArchive{
		SchemaVersion: 1, Adjustments: testutil.Adjustments(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveEvents(domain.EventsArchive{
		SchemaVersion: 1, Source: "fixture", FetchedAt: time.Now().UTC(), Events: testutil.Events(),
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newTestServer(t *testing.T) (*httptest.Server, *api.Server) {
	t.Helper()
	dir := writeFixtures(t)
	runner, err := recompute.NewRunner(filepath.Join(dir, store.StateFile))
	if err != nil {
		t.Fatal(err)
	}
	runner.Now = func() time.Time { return testutil.At("2026-03-02T00:00:00Z") }
	server := &api.Server{Store: store.New(dir), Runner: runner}
	return httptest.NewServer(server.Handler()), server
}

func TestAnalysisAPIReadsAttributionAndAdjustments(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/analysis?from=2026-01&to=2026-02")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("analysis returned %s", resp.Status)
	}
	var analysis report.Analysis
	if err := json.NewDecoder(resp.Body).Decode(&analysis); err != nil {
		t.Fatal(err)
	}
	if analysis.From != "2026-01" || analysis.To != "2026-02" || len(analysis.Periods) != 2 {
		t.Fatalf("unexpected range: %+v", analysis)
	}
	if analysis.Totals.Complete || analysis.Totals.MissingEvents != 2 {
		t.Fatalf("missing costs must remain visible: %+v", analysis.Totals)
	}
	if len(analysis.Adjustments) != 1 || analysis.Adjustments[0].ID != "adj-growth" {
		t.Fatalf("approved cross-period adjustment missing: %+v", analysis.Adjustments)
	}
	if len(analysis.Rules) != 3 {
		t.Fatalf("all rule revisions should be archived and returned: %+v", analysis.Rules)
	}
	pendingFound := false
	for _, rule := range analysis.Rules {
		if rule.ID == "pending-rule" {
			pendingFound = true
			if rule.Approval.Status != "pending" || rule.Approval.ApprovedAt != nil {
				t.Fatal("pending rule approval metadata was not preserved")
			}
		}
	}
	if !pendingFound {
		t.Fatal("pending rule was not returned from the archive")
	}
}

func TestAnalysisPageAndStaticAssets(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	page, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	body := make([]byte, 4096)
	n, _ := page.Body.Read(body)
	if !strings.Contains(string(body[:n]), "模型成本归因") {
		t.Fatalf("page did not render: %s", string(body[:n]))
	}
	asset, err := http.Get(server.URL + "/static/analysis.js")
	if err != nil {
		t.Fatal(err)
	}
	defer asset.Body.Close()
	if asset.StatusCode != http.StatusOK {
		t.Fatalf("static asset returned %s", asset.Status)
	}
}

func TestMissingEventsArchiveIsNotZeroReport(t *testing.T) {
	dir := t.TempDir()
	runner, err := recompute.NewRunner(filepath.Join(dir, store.StateFile))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer((&api.Server{Store: store.New(dir), Runner: runner}).Handler())
	defer server.Close()
	resp, err := http.Get(server.URL + "/api/analysis")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("missing archives should fail explicitly, got %s", resp.Status)
	}
}
