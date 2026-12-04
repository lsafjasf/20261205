package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"usageforecast/internal/api"
	"usageforecast/internal/domain"
	"usageforecast/internal/forecast"
	"usageforecast/internal/mock"
	"usageforecast/internal/store"
)

func seedResult(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	h := mock.GenerateHistory(42)
	scenarios, cv := mock.TrafficScenarios(h, 42)
	tools := []domain.ToolPrice{{Kind: "builtin", PerCall: .002}, {Kind: "external", PerCall: .015}, {Kind: "mcp", PerCall: .008}}
	book := domain.PriceBook{Version: "pv-api", Models: []domain.ModelPrice{
		{ModelID: "gpt-4o", InputPer1M: 18, OutputPer1M: 72, CacheWritePer1M: 22.5, CacheReadPer1M: 2.7, ToolPrices: tools},
		{ModelID: "claude-sonnet-4", InputPer1M: 15, OutputPer1M: 75, CacheWritePer1M: 18.75, CacheReadPer1M: 1.5, ToolPrices: tools},
		{ModelID: "deepseek-chat", InputPer1M: 2, OutputPer1M: 8, CacheWritePer1M: 2.5, CacheReadPer1M: .5, ToolPrices: tools},
	}}
	res, err := forecast.Build(forecast.BuildInput{
		RunID: "api-run", Now: time.Now(), History: h, CycleID: "2026-12",
		CycleStart: mock.NextCycleStart, CycleDays: 30, Book: book,
		Budgets: domain.BudgetDoc{}, Scenarios: scenarios, VolatilityCV: cv,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveResult(dir, res); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendPriceVersion(dir, domain.PriceVersionRecord{Version: "pv-api", Source: "config", Book: book}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendTrafficAdjustment(dir, domain.TrafficAdjustment{VersionID: "tv-1", Scope: "all", Factor: 1, Source: "baseline"}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPageAndAPIs(t *testing.T) {
	dir := seedResult(t)
	srv := httptest.NewServer(api.NewServer(dir, filepath.Join(dir, "config")))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("page status = %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	page := string(body)
	for _, want := range []string{"AI 用量预测页", "pv-api", "sliceTable", "不能替代真实账单"} {
		if !strings.Contains(page, want) {
			t.Errorf("page missing %q", want)
		}
	}

	apiResp, err := http.Get(srv.URL + "/api/result")
	if err != nil {
		t.Fatal(err)
	}
	defer apiResp.Body.Close()
	var result domain.Result
	if err := json.NewDecoder(apiResp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.CycleID != "2026-12" || len(result.Slices) != 48 {
		t.Fatalf("unexpected result: %s slices=%d", result.CycleID, len(result.Slices))
	}

	for _, path := range []string{"/api/sensitivity", "/api/versions", "/api/deviations", "/health"} {
		r, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		r.Body.Close()
		if r.StatusCode != 200 {
			t.Errorf("%s status = %d", path, r.StatusCode)
		}
	}

	missing, err := http.Get(srv.URL + "/no-such-page")
	if err != nil {
		t.Fatal(err)
	}
	missing.Body.Close()
	if missing.StatusCode != 404 {
		t.Fatalf("unknown path status = %d, want 404", missing.StatusCode)
	}
}

func TestPageUnavailableWithoutResult(t *testing.T) {
	dir := t.TempDir()
	srv := httptest.NewServer(api.NewServer(dir, dir))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/result")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d want 503", resp.StatusCode)
	}
}

func TestConfigFilesExistInRepo(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// Package test working dir is internal/api; repo root is two levels up.
	root := filepath.Join(wd, "..", "..")
	for _, rel := range []string{"config/prices.json", "config/budgets.json"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("missing repo config %s: %v", rel, err)
		}
	}
}
