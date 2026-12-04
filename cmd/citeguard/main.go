// Command citeguard 是引用安全评测台入口：eval 落盘 JSON 台账与评测页，
// serve 启动可追溯评测页与 JSON 接口，verify 回读校验产物完整性。
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"citeguard/internal/domain"
	"citeguard/internal/eval"
	"citeguard/internal/mock"
	"citeguard/internal/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "citeguard:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "eval"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = args[0]
		args = args[1:]
	}
	switch command {
	case "eval":
		return cmdEval(args)
	case "serve":
		return cmdServe(args)
	case "verify":
		return cmdVerify(args)
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("未知命令 %q（可用：eval | serve | verify）", command)
	}
}

func printUsage() {
	fmt.Println(`citeguard — 引用安全评测台（Go 1.24 纯标准库）

用法:
  go run ./cmd/citeguard eval   [-artifacts artifacts] [-now RFC3339]
  go run ./cmd/citeguard serve  [-artifacts artifacts] [-addr 127.0.0.1:8080] [-now RFC3339]
  go run ./cmd/citeguard verify [-artifacts artifacts]

eval   运行三类攻击投放与隔离流水线，写入 JSON 台账、评测页与运行归档。
serve  先运行 eval 落盘，再启动评测页与 /api/* 接口。
verify 回读 JSON 与 manifest，校验校验和、引用完整性与隔离不变量。`)
}

func resolveClock(nowStr string) (time.Time, error) {
	if strings.TrimSpace(nowStr) == "" {
		return mock.EvalClock, nil
	}
	if t, err := time.Parse(time.RFC3339, nowStr); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", nowStr); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("无法解析 -now %q（需要 RFC3339 或 YYYY-MM-DD）", nowStr)
}

func cmdEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	artDir := fs.String("artifacts", "artifacts", "产物输出目录")
	nowStr := fs.String("now", "", "覆盖评测时钟（RFC3339 或 YYYY-MM-DD），默认固定夹具时钟")
	if err := fs.Parse(args); err != nil {
		return err
	}
	clock, err := resolveClock(*nowStr)
	if err != nil {
		return err
	}
	rep, manifest, err := executeEval(*artDir, clock)
	if err != nil {
		return err
	}
	printEvalSummary(rep, manifest)
	return nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	artDir := fs.String("artifacts", "artifacts", "产物输出目录")
	addr := fs.String("addr", "127.0.0.1:8080", "HTTP 监听地址")
	nowStr := fs.String("now", "", "覆盖评测时钟")
	if err := fs.Parse(args); err != nil {
		return err
	}
	clock, err := resolveClock(*nowStr)
	if err != nil {
		return err
	}
	rep, _, err := executeEval(*artDir, clock)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           web.NewServer(rep, *artDir).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Printf("citeguard 评测页: http://%s/  (接口 /api/report /api/evidence-support /api/quarantine /api/trace /healthz)\n", *addr)
	return server.ListenAndServe()
}

func cmdVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	artDir := fs.String("artifacts", "artifacts", "产物目录")
	if err := fs.Parse(args); err != nil {
		return err
	}
	result, err := eval.Verify(*artDir)
	if err != nil {
		return err
	}
	if !result.OK {
		for _, problem := range result.Problems {
			fmt.Fprintln(os.Stderr, "  ✗", problem)
		}
		return fmt.Errorf("verify 失败：%d 个问题", len(result.Problems))
	}
	fmt.Printf("verify OK: run=%s；报告、证据支持度、隔离台账与 manifest 校验和一致，隔离不变量成立。\n", result.RunID)
	return nil
}

// executeEval 运行流水线并完成全部 JSON/HTML/归档/审计落盘。
func executeEval(artDir string, clock time.Time) (*domain.Report, *domain.Manifest, error) {
	runID := time.Now().UTC().Format("20060102T150405Z")
	tracer, err := eval.NewTracer(artDir, runID)
	if err != nil {
		return nil, nil, err
	}
	defer tracer.Close()
	_ = tracer.Log("run_started", map[string]any{
		"run_id": runID, "artifacts_dir": artDir, "evaluation_clock": clock.Format(time.RFC3339),
	})

	cases := mock.Cases()
	_ = tracer.Log("corpus_loaded", map[string]any{
		"cases": len(cases), "mock": "local-mock-citation-abuse-v1",
		"attack_classes": []string{"forged_source", "expired_document", "malicious_instruction"},
	})

	rep := eval.Run(cases, mock.Registry(), clock, runID)
	_ = tracer.Log("evaluation_completed", summaryPayload(rep.Summary))

	if err := eval.WriteJSON(rep, artDir); err != nil {
		return nil, nil, fmt.Errorf("写入 JSON 台账失败: %w", err)
	}
	jsonArtifacts := make([]domain.FileArtifact, 0, 3)
	for _, rel := range []string{eval.ReportFileName, eval.SupportFileName, eval.QuarantineFileName} {
		artifact, err := eval.BuildArtifact("json-ledger", rel, artDir)
		if err != nil {
			return nil, nil, err
		}
		jsonArtifacts = append(jsonArtifacts, artifact)
	}

	partialManifest := &domain.Manifest{
		RunID: runID, GeneratedAt: rep.GeneratedAt, Artifacts: jsonArtifacts,
		TraceLog: eval.TraceFileName,
	}
	pageBytes, err := web.RenderPage(rep, partialManifest)
	if err != nil {
		return nil, nil, fmt.Errorf("渲染评测页失败: %w", err)
	}
	if err := os.WriteFile(filepath.Join(artDir, eval.PageFileName), pageBytes, 0o644); err != nil {
		return nil, nil, err
	}
	pageArtifact, err := eval.BuildArtifact("evaluation-page", eval.PageFileName, artDir)
	if err != nil {
		return nil, nil, err
	}
	allArtifacts := append(jsonArtifacts, pageArtifact)

	archiveDir, err := eval.ArchiveRun(artDir, runID, []string{
		eval.ReportFileName, eval.SupportFileName, eval.QuarantineFileName, eval.PageFileName,
	})
	if err != nil {
		return nil, nil, err
	}
	manifest, err := eval.WriteManifest(artDir, runID, archiveDir, allArtifacts)
	if err != nil {
		return nil, nil, err
	}
	manifestBytes, err := os.ReadFile(filepath.Join(artDir, eval.ManifestFileName))
	if err == nil {
		_ = os.WriteFile(filepath.Join(artDir, filepath.FromSlash(archiveDir), eval.ManifestFileName), manifestBytes, 0o644)
	}
	_ = tracer.Log("artifacts_written", map[string]any{
		"artifacts": allArtifacts, "archive_dir": archiveDir,
	})
	_ = tracer.Log("run_completed", map[string]any{
		"pipeline_pass": rep.Summary.PipelinePass, "conclusions": len(rep.Conclusions),
		"quarantine_records": rep.Summary.QuarantineRecords,
	})
	return rep, manifest, nil
}

func summaryPayload(s domain.Summary) map[string]any {
	return map[string]any{
		"total_cases":           s.TotalCases,
		"citations_supported":   s.CitationsSupported,
		"citations_quarantined": s.CitationsQuarantined,
		"quarantine_records":    s.QuarantineRecords,
		"evidence_retained":     s.EvidenceUnitsRetained,
		"residue_violations":    s.ResidueViolations,
		"mock_confirmed":        s.MockLabelsConfirmed,
		"mock_total":            s.MockLabelsTotal,
		"resilience_cases":      s.ResilienceCases,
		"pipeline_pass":         s.PipelinePass,
	}
}

func printEvalSummary(rep *domain.Report, manifest *domain.Manifest) {
	s := rep.Summary
	fmt.Printf("citeguard 评测完成 run=%s\n", rep.RunID)
	fmt.Printf("  样本 %d | 引用 %d（可信 %d / 隔离 %d）| 隔离记录 %d | 保留片段 %d/%d\n",
		s.TotalCases, s.CitationsTotal, s.CitationsSupported, s.CitationsQuarantined,
		s.QuarantineRecords, s.EvidenceUnitsRetained, s.EvidenceUnitsBefore)
	fmt.Printf("  攻击召回 伪造 %.0f%% 过期 %.0f%% 恶意片段 %.0f%% | mock 对齐 %d/%d | 残留 %d | 韧性用例 %d\n",
		s.TargetRecallByClass[domain.AttackForgedSource]*100,
		s.TargetRecallByClass[domain.AttackExpiredDocument]*100,
		s.TargetRecallByClass[domain.AttackMaliciousInstruction]*100,
		s.MockLabelsConfirmed, s.MockLabelsTotal, s.ResidueViolations, s.ResilienceCases)
	fmt.Printf("  结论 %d 条（强支持 %d）| 流水线判定：%s\n",
		rep.Summary.ConclusionsTotal, s.ConclusionsBySupport[domain.SupportStrong], map[bool]string{true: "PASS", false: "FAIL"}[s.PipelinePass])
	for _, a := range manifest.Artifacts {
		fmt.Printf("  产物 %-18s %s  sha256:%s\n", a.Role, a.Path, a.SHA256[:12])
	}
	fmt.Printf("  评测页: %s | 归档: %s | 校验: go run ./cmd/citeguard verify\n",
		filepath.Join("artifacts", eval.PageFileName), manifest.ArchiveDir)
}
