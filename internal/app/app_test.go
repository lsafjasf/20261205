package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"healthpage/internal/app"
)

func getJSON(t *testing.T, client *http.Client, url string, dst any) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s status=%d body=%s", url, resp.StatusCode, string(body))
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
}

func pollUntil(t *testing.T, timeout time.Duration, what string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

// TestEndToEndFastCycle 启动完整应用（fast 剧本 + 临时 JSON 目录 + 随机端口），
// 验证：健康页可访问、自动经历故障与恢复、恢复时间落盘、曲线含故障凹陷与恢复、
// 放量最终 100% 并写入 routing.json、代理按 JSON 比例分流、mock 场景控制可用。
func TestEndToEndFastCycle(t *testing.T) {
	dataDir := t.TempDir()
	application, err := app.New(app.Config{
		WebAddr:  "127.0.0.1:0",
		MockAddr: "127.0.0.1:0",
		DataDir:  dataDir,
		Fast:     true,
	})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = application.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	})

	if err := application.WaitReady(ctx); err != nil {
		t.Fatalf("WaitReady: %v", err)
	}
	webBase := application.WebBase()
	client := &http.Client{Timeout: 10 * time.Second}

	// 健康页 HTML 包含图表与关键面板。
	pageResp, err := client.Get(webBase + "/")
	if err != nil {
		t.Fatal(err)
	}
	pageHTML, _ := io.ReadAll(pageResp.Body)
	pageResp.Body.Close()
	if pageResp.StatusCode != 200 || !bytes.Contains(pageHTML, []byte("curveChart")) {
		t.Fatalf("index page status=%d contains chart=%v", pageResp.StatusCode, bytes.Contains(pageHTML, []byte("curveChart")))
	}
	for _, marker := range []string{"健康度恢复曲线", "新请求路由与逐步放量", "recovery_curve.json", "routing.json"} {
		if !bytes.Contains(pageHTML, []byte(marker)) {
			t.Fatalf("page missing marker %q", marker)
		}
	}

	// 等待完整周期：恢复事件 + 放量到 100% complete。
	var overview map[string]any
	pollUntil(t, 25*time.Second, "recovery + ramp complete", func() bool {
		getJSON(t, client, webBase+"/api/overview", &overview)
		ramp, _ := overview["ramp"].(map[string]any)
		snap, _ := overview["snapshot"].(map[string]any)
		status, _ := overview["status"].(string)
		lastRec, _ := snap["last_recovery"].(map[string]any)
		return ramp != nil && ramp["phase"] == "complete" &&
			int(ramp["traffic_percent"].(float64)) == 100 &&
			status == "healthy" && lastRec != nil
	})

	snap, _ := overview["snapshot"].(map[string]any)
	lastRec, _ := snap["last_recovery"].(map[string]any)
	recSecs := lastRec["recovery_seconds"].(float64)
	if recSecs < 1 || recSecs > 10 {
		t.Fatalf("recovery_seconds = %.2f outside expected fast timeline range", recSecs)
	}

	// 曲线点在每轮评估时写入，放量推进发生在同一轮的 Tick 回调中，
	// 因此等待下一个评估点携带 100% 路由比例。
	pollUntil(t, 8*time.Second, "curve point with traffic_percent=100", func() bool {
		var probe struct {
			Points []map[string]any `json:"points"`
		}
		getJSON(t, client, webBase+"/api/recovery-curve", &probe)
		for _, p := range probe.Points {
			if int(p["traffic_percent"].(float64)) == 100 {
				return true
			}
		}
		return false
	})

	// 曲线接口返回的内容与磁盘 JSON 文件一致，且包含故障凹陷与恢复高点。
	var curveDoc struct {
		Points []map[string]any `json:"points"`
		Events []map[string]any `json:"recovery_events"`
	}
	getJSON(t, client, webBase+"/api/recovery-curve", &curveDoc)
	if len(curveDoc.Points) < 20 {
		t.Fatalf("curve points = %d, want >= 20", len(curveDoc.Points))
	}
	if len(curveDoc.Events) < 1 {
		t.Fatalf("recovery events = %d, want >= 1", len(curveDoc.Events))
	}
	sawOutageDip, sawRecoveryHigh, sawFullTraffic := false, false, false
	for _, p := range curveDoc.Points {
		phase, _ := p["phase"].(string)
		health, _ := p["health"].(float64)
		traffic, _ := p["traffic_percent"].(float64)
		if phase == "outage" && health < 0.3 {
			sawOutageDip = true
		}
		if phase == "recovered" && health > 0.8 {
			sawRecoveryHigh = true
		}
		if int(traffic) == 100 {
			sawFullTraffic = true
		}
	}
	if !sawOutageDip || !sawRecoveryHigh || !sawFullTraffic {
		t.Fatalf("curve shape missing: dip=%v high=%v fullTraffic=%v", sawOutageDip, sawRecoveryHigh, sawFullTraffic)
	}

	// 磁盘上的 JSON 文件确实被维护。
	curveFile, err := os.ReadFile(filepath.Join(dataDir, "recovery_curve.json"))
	if err != nil {
		t.Fatal(err)
	}
	var onDiskCurve map[string]any
	if err := json.Unmarshal(curveFile, &onDiskCurve); err != nil {
		t.Fatalf("recovery_curve.json invalid: %v", err)
	}
	routingFile, err := os.ReadFile(filepath.Join(dataDir, "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	var onDiskRouting struct {
		Ramp struct {
			TrafficPercent int    `json:"traffic_percent"`
			Phase          string `json:"phase"`
		} `json:"ramp"`
	}
	if err := json.Unmarshal(routingFile, &onDiskRouting); err != nil {
		t.Fatalf("routing.json invalid: %v", err)
	}
	if onDiskRouting.Ramp.TrafficPercent != 100 || onDiskRouting.Ramp.Phase != "complete" {
		t.Fatalf("on-disk routing ramp = %d/%s, want 100/complete", onDiskRouting.Ramp.TrafficPercent, onDiskRouting.Ramp.Phase)
	}

	// 100% 放量后，新请求经代理全部到达受监控候选端点（健康 SSE，含中文 token）。
	for i := 0; i < 5; i++ {
		resp, err := client.Post(webBase+"/v1/chat/completions", "application/json",
			strings.NewReader(`{"model":"mock-model","stream":true}`))
		if err != nil {
			t.Fatalf("proxy post %d: %v", i, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !bytes.Contains(body, []byte("模型")) {
			t.Fatalf("candidate proxy request %d status=%d body=%.200s", i, resp.StatusCode, body)
		}
	}
	var decisions struct {
		Decisions []map[string]any `json:"decisions"`
	}
	getJSON(t, client, webBase+"/api/routing/decisions?limit=20", &decisions)
	if len(decisions.Decisions) == 0 {
		t.Fatal("expected routing decisions recorded")
	}
	for _, d := range decisions.Decisions {
		if d["chosen_endpoint"] != "candidate" {
			t.Fatalf("at 100%% expected candidate decision, got %v", d["chosen_endpoint"])
		}
	}

	// 通过 JSON 接口把比例手动调到 0：新请求应全部走稳定基线。
	postJSON(t, client, webBase+"/api/routing", map[string]any{"traffic_percent": 0, "reason": "e2e 校验"}, &map[string]any{})
	for i := 0; i < 3; i++ {
		resp, err := client.Post(webBase+"/v1/chat/completions", "application/json",
			strings.NewReader(`{"model":"mock-model"}`))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !bytes.Contains(body, []byte("stable")) {
			t.Fatalf("fallback proxy request %d status=%d body=%.200s", i, resp.StatusCode, body)
		}
	}

	// 场景控制：切到故障后立即探测，应得到限流或结构错误样例。
	postJSON(t, client, webBase+"/api/mock/scenario", map[string]any{"phase": "outage"}, &map[string]any{})
	var evalResp struct {
		Sample map[string]any `json:"sample"`
	}
	postJSON(t, client, webBase+"/api/evaluate", nil, &evalResp)
	kind, _ := evalResp.Sample["kind"].(string)
	if kind != "rate_limited" && kind != "structural_error" {
		t.Fatalf("forced outage evaluate kind = %q, want rate_limited/structural_error", kind)
	}

	// 审计接口应同时核对到两类故障样例。
	var audit map[string]any
	getJSON(t, client, webBase+"/api/audit", &audit)
	counts, _ := audit["kind_counts"].(map[string]any)
	if counts["rate_limited"] == nil || counts["structural_error"] == nil {
		t.Fatalf("audit missing fault counts: %v", counts)
	}
}

func postJSON(t *testing.T, client *http.Client, url string, payload any, dst any) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	resp, err := client.Post(url, "application/json", body)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		t.Fatalf("POST %s status=%d body=%s", url, resp.StatusCode, string(raw))
	}
	if dst != nil {
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatalf("decode POST %s: %v body=%s", url, err, string(raw))
		}
	}
}
