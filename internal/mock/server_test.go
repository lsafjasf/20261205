package mock_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"tenantdeactivate/internal/mock"
)

func TestMockSamplesAndMutations(t *testing.T) {
	srv := mock.NewServer()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx := context.Background()

	resp, err := http.Get(ts.URL + "/v1/tenants/" + mock.DemoTenantID + "/api-keys")
	if err != nil {
		t.Fatal(err)
	}
	var keysResp struct {
		Items []mock.APIKey `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&keysResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(keysResp.Items) != 4 {
		t.Fatalf("应有 4 个 API Key 样例， got %d", len(keysResp.Items))
	}
	for _, k := range keysResp.Items {
		if len(k.KeyHint) == 0 || !containsMask(k.KeyHint) {
			t.Fatalf("KeyHint 必须是掩码提示: %+v", k)
		}
	}

	// 停用一个 active key。
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/api-keys/ak-t1001-01/disable", nil)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var disabled mock.APIKey
	if err := json.NewDecoder(r.Body).Decode(&disabled); err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK || disabled.Status != "disabled" {
		t.Fatalf("停用失败: status=%d key=%+v", r.StatusCode, disabled)
	}

	// 不存在的资源返回 404。
	req404, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/model-permissions/nope/revoke", nil)
	r404, err := http.DefaultClient.Do(req404)
	if err != nil {
		t.Fatal(err)
	}
	r404.Body.Close()
	if r404.StatusCode != http.StatusNotFound {
		t.Fatalf("不存在权限应 404， got %d", r404.StatusCode)
	}

	// 故障控制：第一次 500，之后恢复 200。
	srv.SetFault("stop_queue", 1)
	reqFault, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/queues/q-t1001-ingest/stop", nil)
	rf, err := http.DefaultClient.Do(reqFault)
	if err != nil {
		t.Fatal(err)
	}
	rf.Body.Close()
	if rf.StatusCode != http.StatusInternalServerError {
		t.Fatalf("故障窗口内应 500， got %d", rf.StatusCode)
	}
	reqOK, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/queues/q-t1001-ingest/stop", nil)
	ro, err := http.DefaultClient.Do(reqOK)
	if err != nil {
		t.Fatal(err)
	}
	ro.Body.Close()
	if ro.StatusCode != http.StatusOK {
		t.Fatalf("故障窗口后应 200， got %d", ro.StatusCode)
	}
}

func containsMask(hint string) bool {
	for _, r := range hint {
		if r == '*' {
			return true
		}
	}
	return false
}
