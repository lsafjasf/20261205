package web_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lsafjasf/driftguard/internal/seed"
	"github.com/lsafjasf/driftguard/internal/service"
	"github.com/lsafjasf/driftguard/internal/state"
	"github.com/lsafjasf/driftguard/internal/web"
)

func setupServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	root, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Seed(root, true); err != nil {
		t.Fatal(err)
	}
	svc, err := service.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Fix(seed.TenantID, false); err != nil {
		t.Fatal(err)
	}
	server, err := web.New(svc)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(server.Handler())
}

func TestDriftPageIsReadableAndContainsScenario(t *testing.T) {
	server := setupServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/?tenant=acme")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("页面状态码 %d", resp.StatusCode)
	}
	page := string(body)
	for _, want := range []string{
		"AI 配置漂移检测", "漂移明细", "批准基线", "手工改动",
		"影响请求预览", "本地 Mock", "审批队列", "pending-approvals.json",
		"已自动修复（基线保留）", "待审批", "ops-zhang", "dev-wang",
		"shadow-gateway.example.net", "shell_exec",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("漂移页缺少关键内容 %q", want)
		}
	}
	if strings.Contains(page, "页面渲染失败") || strings.Contains(page, "can't evaluate field") {
		t.Fatalf("页面模板渲染出错: %s", page)
	}
}

func TestDriftPageRendersEmptyTenantHint(t *testing.T) {
	dir := t.TempDir()
	svc, err := service.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	server, err := web.New(svc)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "driftctl demo") {
		t.Fatalf("空数据页应给出 demo 提示: status=%d body=%s", resp.StatusCode, body)
	}
}

func TestJSONAPIs(t *testing.T) {
	server := setupServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	var health map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&health)
	_ = resp.Body.Close()
	if health["status"] != "ok" {
		t.Fatalf("healthz 异常: %v", health)
	}

	resp, err = http.Get(server.URL + "/api/drift?tenant=acme")
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Summary struct {
			Total            int `json:"total"`
			AutoFixable      int `json:"autoFixable"`
			ApprovalRequired int `json:"approvalRequired"`
		} `json:"summary"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if report.Summary.Total != 10 || report.Summary.AutoFixable != 3 || report.Summary.ApprovalRequired != 7 {
		t.Fatalf("/api/drift 汇总错误: %+v", report.Summary)
	}

	resp, err = http.Get(server.URL + "/api/approvals?tenant=acme")
	if err != nil {
		t.Fatal(err)
	}
	var queue struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&queue); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if queue.Count != 7 {
		t.Fatalf("/api/approvals count 应为 7，got %d", queue.Count)
	}

	resp, err = http.Get(server.URL + "/api/baseline?tenant=acme")
	if err != nil {
		t.Fatal(err)
	}
	var baseline struct {
		Version int `json:"version"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&baseline)
	_ = resp.Body.Close()
	if baseline.Version != 1 {
		t.Fatalf("/api/baseline version 应为 1，got %d", baseline.Version)
	}
}
