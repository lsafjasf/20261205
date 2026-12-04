package routing_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"healthpage/internal/routing"
)

func newTestStore(t *testing.T, cfg routing.Config) *routing.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "routing.json")
	store, err := routing.NewStore(path, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestStorePersistsAndReloadsExternalChanges(t *testing.T) {
	store := newTestStore(t, routing.DefaultConfig("http://127.0.0.1:1", true))
	if got := store.Get().Ramp.TrafficPercent; got != 0 {
		t.Fatalf("seed percent = %d, want 0", got)
	}
	if _, err := store.Update(func(c *routing.Config) { c.Ramp.TrafficPercent = 42 }); err != nil {
		t.Fatal(err)
	}
	if got := store.Get().Ramp.TrafficPercent; got != 42 {
		t.Fatalf("updated percent = %d, want 42", got)
	}
	// 模拟人工/外部进程直接编辑 routing.json。
	time.Sleep(20 * time.Millisecond)
	path := store.Path()
	raw := `{"version":1,"strategy":"percent_split","hold_percent":0,` +
		`"stages":[],"ramp":{"mode":"manual","phase":"manual","armed":false,"stage_index":-1,` +
		`"traffic_percent":77,"hold_percent":0,"confirm_seconds":1,"history":[]},` +
		`"endpoints":[],"routes":[]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := store.ReloadIfChanged()
	if err != nil || !changed {
		t.Fatalf("reload changed=%v err=%v", changed, err)
	}
	if got := store.Get().Ramp.TrafficPercent; got != 77 {
		t.Fatalf("reloaded percent = %d, want 77", got)
	}
}

func TestRouterDeterministicPercentSplit(t *testing.T) {
	candidate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("CANDIDATE"))
	}))
	defer candidate.Close()
	stable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("STABLE"))
	}))
	defer stable.Close()

	cfg := routing.DefaultConfig(candidate.URL, true)
	cfg.Endpoints[0].BaseURL = candidate.URL
	cfg.Endpoints[0].Path = "/"
	cfg.Endpoints[1].BaseURL = stable.URL
	cfg.Endpoints[1].Path = "/"
	store := newTestStore(t, cfg)
	if _, err := store.Update(func(c *routing.Config) {
		c.Ramp.TrafficPercent = 10
		c.Ramp.Mode = "manual"
		c.Ramp.Phase = "manual"
	}); err != nil {
		t.Fatal(err)
	}
	router := routing.NewRouter(store)

	cand, stab := 0, 0
	for i := 0; i < 100; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"x"}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d body=%s", i, rec.Code, rec.Body.String())
		}
		switch rec.Body.String() {
		case "CANDIDATE":
			cand++
		case "STABLE":
			stab++
		default:
			t.Fatalf("unexpected upstream body %q", rec.Body.String())
		}
	}
	if cand != 10 || stab != 90 {
		t.Fatalf("split cand=%d stable=%d, want 10/90", cand, stab)
	}
	if len(router.Decisions(200)) != 100 {
		t.Fatalf("decision ring size = %d, want 100", len(router.Decisions(200)))
	}

	// 相同 X-Request-Id 的分桶结果必须稳定。
	req1 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`))
	req1.Header.Set("X-Request-Id", "fixed-request-id")
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`))
	req2.Header.Set("X-Request-Id", "fixed-request-id")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec1.Body.String() != rec2.Body.String() {
		t.Fatalf("same request id routed differently: %s vs %s", rec1.Body.String(), rec2.Body.String())
	}
}

func TestRampControllerAdvancesAndRollsBack(t *testing.T) {
	store := newTestStore(t, routing.DefaultConfig("http://127.0.0.1:1", true))
	ctrl := routing.NewController(store)
	now := time.Now()

	if _, err := ctrl.OnRecovery(routing.RecoveryInfo{
		RecoveredAt: now, RecoverySeconds: 24.5, FailedSamples: 20,
	}); err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	if cfg.Ramp.Phase != "confirming" || cfg.Ramp.Armed != true || cfg.Ramp.TrafficPercent != 0 {
		t.Fatalf("after recovery: phase=%s armed=%v percent=%d", cfg.Ramp.Phase, cfg.Ramp.Armed, cfg.Ramp.TrafficPercent)
	}

	// 确认期未结束不推进。
	if _, changed := ctrl.Tick(now.Add(100*time.Millisecond), true); changed {
		t.Fatal("must not advance during confirm dwell")
	}
	// 确认期结束且健康 → 10%。
	cfg, changed := ctrl.Tick(now.Add(400*time.Millisecond), true)
	if !changed || cfg.Ramp.TrafficPercent != 10 || cfg.Ramp.Phase != "ramping" {
		t.Fatalf("first advance: changed=%v percent=%d phase=%s", changed, cfg.Ramp.TrafficPercent, cfg.Ramp.Phase)
	}
	// 驻留不足不推进。
	if _, changed := ctrl.Tick(now.Add(700*time.Millisecond), true); changed {
		t.Fatal("must not advance before stage dwell")
	}
	// 驻留结束 → 25%。
	cfg, _ = ctrl.Tick(now.Add(1000*time.Millisecond), true)
	if cfg.Ramp.TrafficPercent != 25 {
		t.Fatalf("second stage percent = %d, want 25", cfg.Ramp.TrafficPercent)
	}
	// 健康度恶化 → 回退到 10%。
	cfg, _ = ctrl.Tick(now.Add(1100*time.Millisecond), false)
	if cfg.Ramp.TrafficPercent != 10 {
		t.Fatalf("rollback percent = %d, want 10", cfg.Ramp.TrafficPercent)
	}
	// 恢复健康后继续推进到 50、100 并完成。
	cfg, _ = ctrl.Tick(now.Add(1700*time.Millisecond), true)
	if cfg.Ramp.TrafficPercent != 25 {
		t.Fatalf("re-advance percent = %d, want 25", cfg.Ramp.TrafficPercent)
	}
	cfg, _ = ctrl.Tick(now.Add(2300*time.Millisecond), true)
	if cfg.Ramp.TrafficPercent != 50 {
		t.Fatalf("percent = %d, want 50", cfg.Ramp.TrafficPercent)
	}
	cfg, _ = ctrl.Tick(now.Add(2900*time.Millisecond), true)
	if cfg.Ramp.TrafficPercent != 100 || cfg.Ramp.Phase != "complete" {
		t.Fatalf("final percent=%d phase=%s, want 100/complete", cfg.Ramp.TrafficPercent, cfg.Ramp.Phase)
	}
	if len(cfg.Ramp.History) < 5 {
		t.Fatalf("history entries = %d, expect ramp + rollback records", len(cfg.Ramp.History))
	}

	// 手动设置后自动 Tick 不再覆盖。
	if _, err := ctrl.SetManualPercent(37, "test manual"); err != nil {
		t.Fatal(err)
	}
	cfg, changed = ctrl.Tick(now.Add(4*time.Second), true)
	if changed || cfg.Ramp.TrafficPercent != 37 || cfg.Ramp.Mode != "manual" {
		t.Fatalf("manual override lost: changed=%v percent=%d mode=%s", changed, cfg.Ramp.TrafficPercent, cfg.Ramp.Mode)
	}
}

func TestRouterMatchesUnknownPath(t *testing.T) {
	store := newTestStore(t, routing.DefaultConfig("http://127.0.0.1:1", true))
	router := routing.NewRouter(store)
	req := httptest.NewRequest(http.MethodGet, "/nope", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown path status = %d, want 404", rec.Code)
	}
}
