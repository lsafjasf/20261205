package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLIDemoEndToEnd(t *testing.T) {
	var stdout, stderr bytes.Buffer
	dir := t.TempDir()
	code := run([]string{"demo", "--data-dir", dir, "--tenant", "t-cli", "--fault-segment", "2"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("demo 退出码应为 0， got %d；stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"租户停用状态页",
		"冻结 frozen（停用未完成，存在失败，等待恢复）",
		"导出分段 #2",
		"已停用 deactivated（全部阶段成功，租户完成停用）",
		"租户 t-cli 停用流程全部成功",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("demo 输出缺少 %q", want)
		}
	}
}

func TestCLIStatusMissingTenant(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"status", "--data-dir", t.TempDir(), "--tenant", "nope"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("缺少租户记录时 status 应退出 1， got %d", code)
	}
	if !strings.Contains(stdout.String(), "尚未找到租户状态记录") {
		t.Fatalf("应渲染空状态页， stdout=%s", stdout.String())
	}
}

func TestCLIHelpAndUnknown(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"help"}, &out, &out); code != 0 {
		t.Fatalf("help 退出码应为 0")
	}
	if !strings.Contains(out.String(), "tenant-deactivate") {
		t.Fatal("帮助输出应包含命令名")
	}
	var errOut bytes.Buffer
	if code := run([]string{"bogus"}, &out, &errOut); code != 2 {
		t.Fatalf("未知命令应退出 2， got %d", code)
	}
}

func TestParseFaultSpec(t *testing.T) {
	cases := []struct {
		spec      string
		target    string
		segment   int
		failTimes int
	}{
		{"export:2:1", "export", 2, 1},
		{"delete:1:2", "delete", 1, 2},
		{"export:0", "export", 0, 1},
		{"revoke_model_permissions:1", "revoke_model_permissions", -1, 1},
		{"stop_task_queues", "stop_task_queues", -1, 1},
	}
	for _, tc := range cases {
		e, err := parseFaultSpec(tc.spec)
		if err != nil {
			t.Fatalf("parse %q: %v", tc.spec, err)
		}
		if e.Target != tc.target || e.Segment != tc.segment || e.FailTimes != tc.failTimes {
			t.Errorf("parse %q = %+v， want target=%s segment=%d times=%d", tc.spec, e, tc.target, tc.segment, tc.failTimes)
		}
	}
	if _, err := parseFaultSpec("export:bad:1"); err == nil {
		t.Fatal("非法分段应报错")
	}
}
