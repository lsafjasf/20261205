package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsafjasf/driftguard/internal/model"
)

func TestDemoCommandEndToEnd(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run([]string{"demo", "--data", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("demo 退出码 %d，stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"DriftGuard", "共 10 项差异", "自动恢复 3 项", "审批 7 项", "基线哈希修复前后一致=true", "pending-approvals.json"} {
		if !strings.Contains(out, want) {
			t.Errorf("demo 输出缺少 %q\n输出:\n%s", want, out)
		}
	}
	queuePath := filepath.Join(dir, "approvals", "acme", "pending-approvals.json")
	raw, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatalf("审批 JSON 未生成: %v", err)
	}
	var queue model.ApprovalQueue
	if err := json.Unmarshal(raw, &queue); err != nil {
		t.Fatalf("审批 JSON 非法: %v", err)
	}
	if queue.Count != 7 {
		t.Fatalf("审批数量应为 7，got %d", queue.Count)
	}
	baselinePath := filepath.Join(dir, "baselines", "acme", "v0001.json")
	info, err := os.Stat(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o444 {
		t.Fatalf("基线权限应为 0444，got %o", info.Mode().Perm())
	}
}

func TestDetectAfterDemoShowsRemainingApprovals(t *testing.T) {
	dir := t.TempDir()
	var demoOut, demoErr bytes.Buffer
	if code := run([]string{"demo", "--data", dir}, &demoOut, &demoErr); code != 0 {
		t.Fatalf("demo 失败: %s", demoErr.String())
	}
	var out, errOut bytes.Buffer
	code := run([]string{"detect", "--data", dir, "--tenant", "acme"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("detect 退出码 %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "共 7 项差异") {
		t.Errorf("修复后检测应只剩 7 项审批漂移，输出:\n%s", out.String())
	}
}

func TestVersionHelpAndUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "1.0.0") {
		t.Fatalf("version 异常 code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := run([]string{"help"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "driftctl") {
		t.Fatalf("help 异常 code=%d", code)
	}
	var badOut, badErr bytes.Buffer
	if code := run([]string{"does-not-exist"}, &badOut, &badErr); code != 2 {
		t.Fatalf("未知命令应返回 2，got %d", code)
	}
}

func TestFixDryRunViaCLI(t *testing.T) {
	dir := t.TempDir()
	var demoOut, demoErr bytes.Buffer
	if code := run([]string{"seed", "--data", dir, "--reset"}, &demoOut, &demoErr); code != 0 {
		t.Fatalf("seed 失败: %s", demoErr.String())
	}
	var out, errOut bytes.Buffer
	code := run([]string{"fix", "--data", dir, "--tenant", "acme", "--dry-run"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("fix --dry-run 失败 code=%d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "dry-run") || !strings.Contains(out.String(), "将自动恢复") {
		t.Errorf("dry-run 输出应包含计划动作:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "approvals", "acme", "pending-approvals.json")); !os.IsNotExist(err) {
		t.Fatal("dry-run 不应生成审批 JSON")
	}
}
