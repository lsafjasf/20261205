package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRunDemoEndToEndAndVerify(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config", "routing.json")
	dataDir := filepath.Join(dir, "data")

	var buf bytes.Buffer
	if err := RunDemo(cfgPath, dataDir, &buf); err != nil {
		t.Fatalf("RunDemo 失败: %v\n输出:\n%s", err, buf.String())
	}

	for _, name := range []string{"routing_records.json", "config_versions.json", "budget_state.json"} {
		if _, err := os.Stat(filepath.Join(dataDir, name)); err != nil {
			t.Fatalf("demo 未生成 %s: %v", name, err)
		}
	}

	// demo 结束后配置文件应恢复为基线 v1。
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("cfg-20261205-001")) {
		t.Fatalf("demo 结束应恢复基线 v1 配置")
	}

	// 再次运行 demo 应可重复（幂等剧本）。
	if err := RunDemo(cfgPath, dataDir, &bytes.Buffer{}); err != nil {
		t.Fatalf("重复 RunDemo 失败: %v", err)
	}
}

func TestUsagePrintsSubcommands(t *testing.T) {
	var buf bytes.Buffer
	printUsage(&buf)
	out := buf.String()
	for _, want := range []string{"demo", "serve", "route", "records", "verify", "/api/route"} {
		if !bytes.Contains([]byte(out), []byte(want)) {
			t.Fatalf("用法输出缺少 %s", want)
		}
	}
}
