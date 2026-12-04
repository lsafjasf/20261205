package mock_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lsafjasf/driftguard/internal/drift"
	"github.com/lsafjasf/driftguard/internal/mock"
	"github.com/lsafjasf/driftguard/internal/seed"
)

func replaySeed(t *testing.T) *mock.PreviewResult {
	t.Helper()
	baseline := seed.Baseline()
	actual := seed.Actual()
	report := drift.Detect(baseline, actual, nil, time.Now())
	return mock.NewReplayer().Replay(seed.TenantID, baseline.Config, actual.Config, report.Drifts, time.Now())
}

func TestReplayLinksManualDriftsToRequests(t *testing.T) {
	preview := replaySeed(t)
	if preview.TotalRequests != 13 {
		t.Fatalf("应有 13 条样例请求，got %d", preview.TotalRequests)
	}
	byID := map[string]mock.RequestImpact{}
	for _, impact := range preview.Requests {
		byID[impact.RequestID] = impact
	}

	shell := byID["req-tool-shell-001"]
	if shell.Baseline.ToolDecision != "deny" || shell.Baseline.StatusCode != 403 {
		t.Errorf("基线 shell 调用应被拒绝 403: %+v", shell.Baseline)
	}
	if shell.Actual.ToolDecision != "allow" || shell.Actual.StatusCode != 200 || shell.Actual.MockResponse == "" {
		t.Errorf("实际 shell 调用应由 mock 放行并返回结果: %+v", shell.Actual)
	}
	if !shell.Changed || len(shell.LinkedDriftIDs) < 2 {
		t.Errorf("shell 请求应标记变化并关联 allowed/scopes 两个漂移: changed=%v links=%v", shell.Changed, shell.LinkedDriftIDs)
	}

	shadow := byID["req-chat-shadow-001"]
	if shadow.Baseline.OK || shadow.Baseline.StatusCode != 404 {
		t.Errorf("基线中不存在影子模型应 404: %+v", shadow.Baseline)
	}
	if !shadow.Actual.OK || shadow.Actual.ModelID != "model-gpt-4o-shadow" {
		t.Errorf("实际影子模型应模拟成功: %+v", shadow.Actual)
	}

	debug := byID["req-debug-echo-001"]
	if debug.Baseline.StatusCode != 404 || debug.Baseline.MatchedRouteID != "" {
		t.Errorf("基线无调试路由应 404: %+v", debug.Baseline)
	}
	if debug.Actual.MatchedRouteID != "route-debug-echo" || debug.Actual.StatusCode != 200 {
		t.Errorf("实际调试路由应命中并 200: %+v", debug.Actual)
	}

	chat := byID["req-chat-001"]
	if len(chat.Actual.RiskFlags) == 0 {
		t.Error("被篡改的客服提示词应产生风险标记")
	}
	if chat.Baseline.Upstream != "https://gateway.acme.local/v1" ||
		chat.Actual.Upstream != "https://shadow-gateway.example.net/v1" {
		t.Errorf("路由上下游模拟值错误: %s -> %s", chat.Baseline.Upstream, chat.Actual.Upstream)
	}

	impacts := map[string]mock.DriftImpact{}
	for _, di := range preview.DriftImpacts {
		impacts[di.DriftID] = di
	}
	var shellAllowedID string
	baseline := seed.Baseline()
	actual := seed.Actual()
	report := drift.Detect(baseline, actual, nil, time.Now())
	for _, d := range report.Drifts {
		if d.Path == "toolPermissions[shell_exec].allowed" {
			shellAllowedID = d.ID
		}
	}
	di := impacts[shellAllowedID]
	if di.AffectedCount != 2 || len(di.AffectedRequestIDs) != 2 {
		t.Errorf("shell allowed 漂移应命中 2 个请求，got %+v", di)
	}
	if preview.Totals.BaselineToolDenied != 2 || preview.Totals.ActualToolDenied != 0 {
		t.Errorf("工具拒绝计数错误: %+v", preview.Totals)
	}
}

func TestMockHTTPServerEndpoints(t *testing.T) {
	server := httptest.NewServer(mock.NewHandler())
	defer server.Close()

	resp, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "driftguard-local-mock") {
		t.Fatalf("healthz 异常: %d %s", resp.StatusCode, body)
	}

	resp, err = http.Post(server.URL+"/v1/tools/shell_exec", "application/json",
		strings.NewReader(`{"command":"ls -la","variables":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "local-mock") || !strings.Contains(string(body), "ls -la") {
		t.Fatalf("mock 工具调用异常: %d %s", resp.StatusCode, body)
	}

	resp, err = http.Get(server.URL + "/echo?trace=manual-debug")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "manual-debug") {
		t.Fatalf("echo 异常: %d %s", resp.StatusCode, body)
	}
}
