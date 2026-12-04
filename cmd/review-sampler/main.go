package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"review-sampler/internal/coverage"
	"review-sampler/internal/model"
	"review-sampler/internal/review"
	"review-sampler/internal/sampler"
	"review-sampler/internal/store"
)

type paths struct {
	candidates string
	library    string
	evalSet    string
	decisions  string
	report     string
	page       string
}

func defaultPaths(base string) paths {
	return paths{
		candidates: filepath.Join(base, "data", "mock", "candidates.json"),
		library:    filepath.Join(base, "data", "sample_library.json"),
		evalSet:    filepath.Join(base, "data", "eval_set.json"),
		decisions:  filepath.Join(base, "data", "mock", "decisions.json"),
		report:     filepath.Join(base, "data", "sampling_report.json"),
		page:       filepath.Join(base, "data", "coverage.html"),
	}
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "sample":
		err = runSample(os.Args[2:])
	case "review":
		err = runReview(os.Args[2:])
	case "coverage":
		err = runCoverage(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法: review-sampler <sample|review|coverage> [参数]")
	fmt.Fprintln(os.Stderr, "  sample   分层抽样并生成 JSON 报告与 HTML 覆盖页")
	fmt.Fprintln(os.Stderr, "  review   应用 mock 复核结论，否决样本回写评测集")
	fmt.Fprintln(os.Stderr, "  coverage 读取覆盖页并显示采样比例与覆盖缺口")
}

func runSample(args []string) error {
	fs := flag.NewFlagSet("sample", flag.ContinueOnError)
	base := fs.String("data", ".", "数据目录根路径")
	ratio := fs.Float64("ratio", 0.3, "目标采样比例 (0-1)")
	seed := fs.Int64("seed", 42, "确定性随机种子")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *ratio <= 0 || *ratio > 1 {
		return fmt.Errorf("采样比例必须在 (0,1] 区间，当前 %v", *ratio)
	}
	p := defaultPaths(*base)

	var candidates []model.Sample
	found, err := store.LoadJSON(p.candidates, &candidates)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("候选样本文件不存在: %s", p.candidates)
	}

	_, library, report := sampler.Select(candidates, *ratio, *seed)
	if report.FailureTotal > 0 && report.FailureSampled == 0 {
		return fmt.Errorf("抽样结果未包含任何失败案例，违反分层复核要求")
	}

	if err := store.SaveJSON(p.library, library); err != nil {
		return err
	}
	if err := store.SaveJSON(p.report, report); err != nil {
		return err
	}
	page, err := coverage.RenderHTML(report)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.page), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p.page, page, 0o644); err != nil {
		return fmt.Errorf("写入覆盖页: %w", err)
	}

	fmt.Printf("抽样完成: 候选 %d，去重后 %d，抽中 %d（失败 %d/%d，成功 %d/%d）\n",
		report.CandidateCount, report.AfterMergeCount, report.SampledCount,
		report.FailureSampled, report.FailureTotal,
		report.SuccessSampled, report.SuccessTotal)
	fmt.Printf("样本库: %s\n报告:   %s\n覆盖页: %s\n",
		p.library, p.report, p.page)
	return nil
}

func runReview(args []string) error {
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	base := fs.String("data", ".", "数据目录根路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p := defaultPaths(*base)

	var report model.Report
	if _, err := store.LoadJSON(p.report, &report); err != nil {
		return err
	}
	if len(report.SampledIDs) == 0 {
		return fmt.Errorf("%s 中没有抽样记录，请先执行 sample", p.report)
	}

	var library []model.Sample
	if _, err := store.LoadJSON(p.library, &library); err != nil {
		return err
	}
	evalSet := []model.EvalCase{}
	if _, err := store.LoadJSON(p.evalSet, &evalSet); err != nil {
		return err
	}
	var decisions []model.Decision
	if _, err := store.LoadJSON(p.decisions, &decisions); err != nil {
		return err
	}

	library, evalSet, result, err := review.Apply(
		library, evalSet, decisions, report.SampledIDs, time.Now().UTC())
	if err != nil {
		return err
	}

	if err := store.SaveJSON(p.library, library); err != nil {
		return err
	}
	if err := store.SaveJSON(p.evalSet, evalSet); err != nil {
		return err
	}
	report.WritebackRejected = result.RejectedWritten
	report.WritebackEvalTotal = result.EvalTotal
	if err := store.SaveJSON(p.report, report); err != nil {
		return err
	}
	page, err := coverage.RenderHTML(report)
	if err != nil {
		return err
	}
	if err := os.WriteFile(p.page, page, 0o644); err != nil {
		return err
	}

	fmt.Printf("复核完成: 应用 %d 条，跳过 %d 条；否决回写 %d 条，评测集共 %d 条\n",
		len(result.Applied), len(result.Skipped),
		result.RejectedWritten, result.EvalTotal)
	if len(result.Skipped) > 0 {
		fmt.Printf("跳过的决定（非本次抽样或不存在）: %v\n", result.Skipped)
	}
	fmt.Printf("样本库: %s\n评测集: %s\n", p.library, p.evalSet)
	return nil
}

func runCoverage(args []string) error {
	fs := flag.NewFlagSet("coverage", flag.ContinueOnError)
	base := fs.String("data", ".", "数据目录根路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p := defaultPaths(*base)

	report, err := coverage.ReadPage(p.page)
	if err != nil {
		return err
	}
	fmt.Print(coverage.FormatSummary(report))
	fmt.Println("\n覆盖缺口:")
	fmt.Print(coverage.FormatGaps(report))
	fmt.Printf("\n数据已从覆盖页读回: %s\n", p.page)
	return nil
}
