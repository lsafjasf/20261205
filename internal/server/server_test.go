package server

import (
	"bytes"
	"contextbudget/internal/budget"
	"contextbudget/internal/web"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	srv, err := New(budget.NewStore(path))
	if err != nil {
		t.Fatalf("创建服务失败: %v", err)
	}
	return srv, srv.Handler(web.Handler())
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestStateAndIndexServed(t *testing.T) {
	_, h := newTestServer(t)
	code, body := doJSON(t, h, http.MethodGet, "/api/state", nil)
	if code != http.StatusOK {
		t.Fatalf("状态接口应 200，得到 %d", code)
	}
	if body["summary"] == nil || body["engine"] == nil {
		t.Fatal("状态响应缺少 summary 或 engine")
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("上下文预算")) {
		t.Fatal("内嵌首页应正常返回")
	}
}

func TestAdjustLockedReturnsConflictAndFailure(t *testing.T) {
	_, h := newTestServer(t)
	code, _ := doJSON(t, h, http.MethodPost, "/api/blocks/history/lock", map[string]bool{"locked": true})
	if code != http.StatusOK {
		t.Fatalf("锁定应成功，得到 %d", code)
	}
	code, body := doJSON(t, h, http.MethodPost, "/api/blocks/history/allocation", map[string]int{"allocated": 1})
	if code != http.StatusConflict {
		t.Fatalf("锁定块调整应 409，得到 %d", code)
	}
	if body["failure"] == nil || body["state"] == nil {
		t.Fatal("拒绝响应应同时包含失败记录与最新状态")
	}
	state := body["state"].(map[string]any)
	failures := state["state"].(map[string]any)["failures"].([]any)
	if len(failures) == 0 {
		t.Fatal("失败记录必须持久化进状态")
	}
}

func TestSnapshotPersistsReceipt(t *testing.T) {
	_, h := newTestServer(t)
	code, body := doJSON(t, h, http.MethodPost, "/api/snapshots", map[string]string{"reason": "接口测试"})
	if code != http.StatusOK {
		t.Fatalf("快照应成功，得到 %d", code)
	}
	snap := body["snapshot"].(map[string]any)
	receipt := snap["receipt"].(map[string]any)
	if receipt["checksum"] == "" || receipt["accepted"] != true {
		t.Fatal("快照应附带校验通过的回执")
	}
}

func TestCompressAsyncLifecycle(t *testing.T) {
	srv, h := newTestServer(t)
	code, body := doJSON(t, h, http.MethodPost, "/api/blocks/tool/compress", map[string]any{})
	if code != http.StatusAccepted || body["status"] != "processing" {
		t.Fatalf("压缩应进入 processing，得到 %d %v", code, body)
	}

	deadline := time.Now().Add(3 * time.Second)
	var done bool
	for time.Now().Before(deadline) {
		_, stateBody := doJSON(t, h, http.MethodGet, "/api/state", nil)
		stateNode, ok := stateBody["state"].(map[string]any)
		if !ok {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		blocks, ok := stateNode["blocks"].([]any)
		if !ok {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		for _, item := range blocks {
			b, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if b["key"] == "tool" {
				if comp, ok := b["compression"].(map[string]any); ok && comp != nil && b["processing"] != true {
					done = true
				}
			}
		}
		if done {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !done {
		t.Fatal("异步压缩未在时限内落真实差异并清除处理状态")
	}
	_ = srv
}
