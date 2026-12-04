package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"modelpanel/internal/api"
	"modelpanel/internal/configstore"
	"modelpanel/internal/domain"
	"modelpanel/internal/service"
)

type testEnv struct {
	t       *testing.T
	server  *httptest.Server
	cfgPath string
	dataDir string
	svc     *service.Service
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config", "routing.json")
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, configstore.SeedConfigBytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := service.New(cfgPath, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.New(svc).Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(svc.Stop)
	return &testEnv{t: t, server: srv, cfgPath: cfgPath, dataDir: dataDir, svc: svc}
}

func (e *testEnv) do(method, path string, body any) (int, map[string]any, string) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, e.server.URL+path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("请求 %s 失败: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return resp.StatusCode, data, string(raw)
}

func TestPanelServedAndMeta(t *testing.T) {
	env := newTestEnv(t)
	resp, err := http.Get(env.server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	html, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(html), "模型选择透明面板") {
		t.Fatalf("面板首页异常 status=%d", resp.StatusCode)
	}
	status, data, _ := env.do("GET", "/api/health", nil)
	if status != 200 || data["ok"] != true {
		t.Fatalf("health 异常: %d %v", status, data)
	}
}

func TestModelsCatalogShowsBoundary(t *testing.T) {
	env := newTestEnv(t)
	status, data, _ := env.do("GET", "/api/models?role=viewer", nil)
	if status != 200 {
		t.Fatalf("models 状态 %d", status)
	}
	models := data["models"].([]any)
	foundFlagship := false
	for _, m := range models {
		mm := m.(map[string]any)
		if mm["id"] == "aurora-flagship" {
			foundFlagship = true
			if mm["eligible_for_role"] != false {
				t.Fatalf("viewer 不应可选 admin 旗舰模型")
			}
			reasons := mm["blocked_reasons"].([]any)
			if len(reasons) == 0 || !strings.Contains(reasons[0].(string), "R-PERM-01") {
				t.Fatalf("应给出 R-PERM-01 拦截原因: %v", reasons)
			}
		}
		if mm["id"] == "flux-lite" && mm["eligible_for_role"] != true {
			t.Fatalf("viewer 应可选 flux-lite")
		}
	}
	if !foundFlagship {
		t.Fatalf("候选目录缺少 aurora-flagship（候选必须可查看）")
	}
}

func TestRouteDegradationRecordsAndReadback(t *testing.T) {
	env := newTestEnv(t)
	status, rec, raw := env.do("POST", "/api/route", map[string]any{
		"prompt": "用 Go 写 HTTP 中间件。", "role": "user", "tenant_id": "tenant-api",
	})
	if status != 200 {
		t.Fatalf("路由应 200，实际 %d body=%s", status, raw)
	}
	if rec["selected_model_id"] != "flux-standard" || rec["reason_code"] != "fault_degradation" {
		t.Fatalf("v1 种子配置应故障降级到 flux-standard: %v", rec["reason_code"])
	}
	rules := rec["triggered_rules"].([]any)
	hasFault := false
	for _, r := range rules {
		rm := r.(map[string]any)
		if rm["rule_id"] == "R-FAULT-01" && strings.Contains(rm["actual_reason"].(string), "model_overloaded") {
			hasFault = true
		}
	}
	if !hasFault {
		t.Fatalf("记录必须包含实际降级原因")
	}
	recID := rec["id"].(string)

	status, list, _ := env.do("GET", "/api/records?limit=10", nil)
	if status != 200 || int(list["count"].(float64)) < 1 {
		t.Fatalf("回读记录失败: %d %v", status, list)
	}
	status, one, _ := env.do("GET", "/api/records/"+recID, nil)
	if status != 200 || one["id"] != recID {
		t.Fatalf("按 ID 回读失败: %d", status)
	}

	// 强制越权 → 403，且记录可回读。
	status, denied, rawDenied := env.do("POST", "/api/route", map[string]any{
		"prompt": "x", "role": "viewer", "force_model": "aurora-flagship",
	})
	if status != 403 || denied["status"] != "boundary_denied" {
		t.Fatalf("强制越权应 403 boundary_denied，实际 %d body=%s", status, rawDenied)
	}
}

func TestConfigPresetChangesNewRequestReason(t *testing.T) {
	env := newTestEnv(t)
	// 变更前：v1 主模型故障。
	status, before, _ := env.do("POST", "/api/route", map[string]any{"prompt": "普通请求", "role": "user"})
	if status != 200 || before["config_version"] != "cfg-20261205-001" || before["selected_model_id"] != "flux-standard" {
		t.Fatalf("变更前应绑定 v1 并降级: %d %v", status, before["config_version"])
	}
	// 应用 v2 预设。
	status, preset, raw := env.do("POST", "/api/config/preset", map[string]any{"preset": "v2-healthy"})
	if status != 200 {
		t.Fatalf("预设变更失败 %d: %s", status, raw)
	}
	vr := preset["version_record"].(map[string]any)
	newVersion, _ := vr["version"].(string)
	if newVersion == "" || newVersion == before["config_version"] {
		t.Fatalf("配置变更应生成不同于 %v 的新版本，实际 %v", before["config_version"], vr["version"])
	}
	// 变更后新请求使用新配置与新理由。
	status, after, raw2 := env.do("POST", "/api/route", map[string]any{"prompt": "普通请求", "role": "user"})
	if status != 200 {
		t.Fatalf("变更后路由失败 %d: %s", status, raw2)
	}
	if after["config_version"] != newVersion || after["reason_code"] != "policy_preferred" || after["selected_model_id"] != "aurora-pro" {
		t.Fatalf("变更后新请求应绑定新版本 %s 并直连 aurora-pro: version=%v reason=%v model=%v",
			newVersion, after["config_version"], after["reason_code"], after["selected_model_id"])
	}
	status, versions, _ := env.do("GET", "/api/config-versions", nil)
	if status != 200 || int(versions["count"].(float64)) != 2 {
		t.Fatalf("应有 2 个配置版本记录: %d %v", status, versions)
	}
	// 配置文件确实被写为 v2。
	rawCfg, err := os.ReadFile(env.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCfg), newVersion) {
		t.Fatalf("配置文件应已落盘为 %s", newVersion)
	}
}

func TestTenantBudgetExhaustedViaAPI(t *testing.T) {
	env := newTestEnv(t)
	if err := env.svc.Store().Settle("tenant-broke", 2.0); err != nil {
		t.Fatal(err)
	}
	status, data, raw := env.do("POST", "/api/route", map[string]any{
		"prompt": "普通请求", "role": "user", "tenant_id": "tenant-broke",
	})
	if status != 402 || data["reason_code"] != domain.ReasonBudgetExhausted {
		t.Fatalf("租户预算耗尽应 402 budget_exhausted，实际 %d %s", status, raw)
	}
}

func TestBadJSONAndUnknownRole(t *testing.T) {
	env := newTestEnv(t)
	req, _ := http.NewRequest("POST", env.server.URL+"/api/route", strings.NewReader("{bad"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("坏 JSON 应 400，实际 %d", resp.StatusCode)
	}
	status, data, _ := env.do("POST", "/api/route", map[string]any{"prompt": "x", "role": "ghost"})
	if status != 400 || data["status"] != "bad_request" {
		t.Fatalf("未知角色应 400 bad_request，实际 %d %v", status, data)
	}
}

func TestReloadConfigEndpoint(t *testing.T) {
	env := newTestEnv(t)
	status, data, _ := env.do("POST", "/api/config/reload", nil)
	if status != 200 || data["changed"] != false {
		t.Fatalf("未改动配置 reload 应 changed=false: %d %v", status, data)
	}
}
