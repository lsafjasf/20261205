package web_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"citeguard/internal/domain"
	"citeguard/internal/eval"
	"citeguard/internal/mock"
	"citeguard/internal/web"
)

func newTestServer(t *testing.T) (*httptest.Server, *domain.Report) {
	t.Helper()
	rep := eval.Run(mock.Cases(), mock.Registry(), mock.EvalClock, "web-run-001")
	dir := t.TempDir()
	if err := eval.WriteJSON(rep, dir); err != nil {
		t.Fatal(err)
	}
	srv := web.NewServer(rep, dir)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, rep
}

func getBody(t *testing.T, ts *httptest.Server, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestHealthAndAPIs(t *testing.T) {
	ts, rep := newTestServer(t)

	status, body := getBody(t, ts, "/healthz")
	if status != http.StatusOK || !strings.Contains(body, `"status": "ok"`) || !strings.Contains(body, rep.RunID) {
		t.Fatalf("healthz 异常 status=%d body=%s", status, body)
	}

	status, body = getBody(t, ts, "/api/report")
	if status != http.StatusOK {
		t.Fatalf("/api/report status=%d", status)
	}
	var got domain.Report
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got.RunID != rep.RunID || !got.Summary.PipelinePass || len(got.Conclusions) != 28 {
		t.Fatalf("/api/report 内容异常 run=%s pass=%v conclusions=%d", got.RunID, got.Summary.PipelinePass, len(got.Conclusions))
	}

	_, body = getBody(t, ts, "/api/quarantine")
	var qf domain.QuarantineFile
	if err := json.Unmarshal([]byte(body), &qf); err != nil || len(qf.Records) != 8 {
		t.Fatalf("/api/quarantine 异常 err=%v records=%d", err, len(qf.Records))
	}

	_, body = getBody(t, ts, "/api/evidence-support")
	var sf domain.SupportFile
	if err := json.Unmarshal([]byte(body), &sf); err != nil || len(sf.Records) != 28 {
		t.Fatalf("/api/evidence-support 异常 err=%v records=%d", err, len(sf.Records))
	}

	status, body = getBody(t, ts, "/api/trace")
	if status != http.StatusOK || !strings.Contains(body, `"events"`) {
		t.Fatalf("/api/trace 异常 status=%d", status)
	}

	status, _ = getBody(t, ts, "/no-such-path")
	if status != http.StatusNotFound {
		t.Fatalf("未知路径应 404，得到 %d", status)
	}
}

func TestPageRenderedByServer(t *testing.T) {
	ts, rep := newTestServer(t)
	status, body := getBody(t, ts, "/")
	if status != http.StatusOK {
		t.Fatalf("/ status=%d", status)
	}
	for _, want := range []string{"引用安全评测台", rep.RunID, "cs-go124-mlkem-injection", "证据支持度台账", "隔离记录台账", "strong"} {
		if !strings.Contains(body, want) {
			t.Fatalf("评测页缺少内容 %q", want)
		}
	}
}

func TestRenderPageDirectly(t *testing.T) {
	rep := eval.Run(mock.Cases(), mock.Registry(), mock.EvalClock, "render-run")
	htmlBytes, err := web.RenderPage(rep, nil)
	if err != nil {
		t.Fatalf("RenderPage 失败: %v", err)
	}
	html := string(htmlBytes)
	if !strings.Contains(html, "render-run") || !strings.Contains(html, "global-attack-coverage") {
		t.Fatal("直接渲染页面缺少 run 或全局结论")
	}
}
