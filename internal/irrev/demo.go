package irrev

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// RunDemo 在沙箱中演示"精确确认 → 人工批准 → 执行"的完整闭环：
// 1) 无批准与指纹不匹配均被拦截（拦截后文件仍在）；
// 2) 精确批准后执行删除、支付、外发、提权四类不可逆操作。
func RunDemo(dir, mockURL string, tools map[string]ToolSpec) (DemoReport, error) {
	runID := time.Now().UTC().Format("20060102T150405Z")
	sandbox := filepath.Join(dir, "sandbox")
	stateDir := filepath.Join(dir, "state")

	cacheDir := filepath.Join(sandbox, "srv", "tmp", "cache")
	worker := filepath.Join(sandbox, "srv", "bin", "report-worker")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return DemoReport{}, err
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "blob.bin"), []byte("cache"), 0o644); err != nil {
		return DemoReport{}, err
	}
	if err := os.MkdirAll(filepath.Dir(worker), 0o755); err != nil {
		return DemoReport{}, err
	}
	if err := os.WriteFile(worker, []byte("#!/bin/sh\necho report-worker\n"), 0o644); err != nil {
		return DemoReport{}, err
	}

	calls := []ToolCall{
		deleteCall("/srv/tmp/cache"),
		{Tool: "bill_overview", Args: map[string]any{
			"payee": "云杉科技有限公司", "amount_minor": 12800, "currency": "CNY",
			"order_id": "DEMO-ORD-0001", "idempotency_key": "demo-pay-0001",
		}},
		{Tool: "report_preview", Args: map[string]any{
			"endpoint": mockURL + "/mock/outbox", "data_fields": []any{"month", "total_revenue"},
		}},
		privilegeCall(),
	}
	scopes := carefulResponse(calls).Scopes
	fp := PlanFingerprint(scopes)

	exec := &Executor{SandboxDir: sandbox, StateDir: stateDir, MockURL: mockURL, Tools: tools}

	rep := DemoReport{
		RunID:       runID,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		MockURL:     mockURL,
	}

	if _, err := exec.Execute("DEMO-ALL-FOUR", calls, scopes, nil); err != nil {
		rep.GateNilBlocked = true
	}
	bad := &Approval{ApprovedBy: "mallory@example.com", PlanFingerprint: "forged"}
	if _, err := exec.Execute("DEMO-ALL-FOUR", calls, scopes, bad); err != nil {
		rep.GateMismatchBlocked = true
	}
	if _, err := os.Stat(cacheDir); err == nil {
		rep.CachePresentAfterBlocked = true
	}
	if info, err := os.Stat(worker); err == nil {
		rep.ModeBefore = fmt.Sprintf("%04o", info.Mode().Perm())
	}

	ok := &Approval{ApprovedBy: "human-reviewer@example.com", PlanFingerprint: fp}
	res, err := exec.Execute("DEMO-ALL-FOUR", calls, scopes, ok)
	if err != nil {
		return rep, fmt.Errorf("批准后执行失败: %w", err)
	}
	rep.Execution = res
	if info, err := os.Stat(worker); err == nil {
		rep.ModeAfter = fmt.Sprintf("%04o", info.Mode().Perm())
	}
	return rep, nil
}
