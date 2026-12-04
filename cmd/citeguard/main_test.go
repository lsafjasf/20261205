package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"citeguard/internal/eval"
	"citeguard/internal/mock"
)

func TestExecuteEvalArtifactsAndVerify(t *testing.T) {
	dir := t.TempDir()
	rep, manifest, err := executeEval(dir, mock.EvalClock)
	if err != nil {
		t.Fatalf("executeEval 失败: %v", err)
	}
	if rep == nil || manifest == nil {
		t.Fatal("报告或清单为空")
	}
	if !rep.Summary.PipelinePass {
		t.Fatalf("流水线应 PASS: %+v", rep.Summary)
	}

	result, err := eval.Verify(dir)
	if err != nil {
		t.Fatalf("verify 执行失败: %v", err)
	}
	if !result.OK {
		t.Fatalf("verify 发现问题: %v", result.Problems)
	}

	page, err := os.ReadFile(filepath.Join(dir, eval.PageFileName))
	if err != nil {
		t.Fatalf("评测页未写入: %v", err)
	}
	html := string(page)
	for _, want := range []string{rep.RunID, "引用安全评测台", "cs-go124-mlkem-injection", "quarantine-records.json", "citation-trace.jsonl"} {
		if !strings.Contains(html, want) {
			t.Fatalf("评测页缺少可追溯内容 %q", want)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, manifest.ArchiveDir, eval.PageFileName)); err != nil {
		t.Fatalf("运行归档缺少评测页: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, manifest.ArchiveDir, eval.ManifestFileName)); err != nil {
		t.Fatalf("运行归档缺少清单: %v", err)
	}

	events, err := eval.ReadTrace(dir)
	if err != nil {
		t.Fatal(err)
	}
	sawCompleted := false
	for _, ev := range events {
		if ev.Type == "run_completed" && ev.RunID == rep.RunID {
			sawCompleted = true
		}
	}
	if !sawCompleted {
		t.Fatal("审计流缺少 run_completed 事件")
	}
}

func TestResolveClock(t *testing.T) {
	got, err := resolveClock("")
	if err != nil || !got.Equal(mock.EvalClock) {
		t.Fatalf("默认时钟应为夹具固定时钟, got=%v err=%v", got, err)
	}
	got, err = resolveClock("2026-01-02")
	if err != nil || got.Year() != 2026 || got.Month() != 1 || got.Day() != 2 {
		t.Fatalf("日期时钟解析异常: %v %v", got, err)
	}
	if _, err := resolveClock("not-a-date"); err == nil {
		t.Fatal("非法时钟应报错")
	}
}
