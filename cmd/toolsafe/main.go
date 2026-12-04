package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"toolpolicy/internal/mock"
	"toolpolicy/internal/model"
	"toolpolicy/internal/render"
	"toolpolicy/internal/runner"
	"toolpolicy/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = runCommand(os.Args[2:])
	case "demo":
		err = demoCommand(os.Args[2:])
	case "page":
		err = pageCommand(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "toolsafe:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage:
  toolsafe run  [-rules config/rules.json] [-samples mock/samples.json]
               [-responses mock/responses.json] [-out artifacts]
               [-previous artifacts/evaluation.json] [-reset] [-now RFC3339]
  toolsafe demo [-baseline-rules testdata/rules-baseline.json]
               [-rules config/rules.json] [-out artifacts] [-now RFC3339]
  toolsafe page [-eval artifacts/evaluation.json] [-out artifacts/security-policy.html]
`)
}

type commonFlags struct {
	rules     string
	samples   string
	responses string
	out       string
	now       string
}

func addCommonFlags(set *flag.FlagSet, baseDir string) *commonFlags {
	flags := &commonFlags{}
	set.StringVar(&flags.rules, "rules", filepath.Join(baseDir, "config/rules.json"), "current rule versions")
	set.StringVar(&flags.samples, "samples", filepath.Join(baseDir, "mock/samples.json"), "permission-boundary samples")
	set.StringVar(&flags.responses, "responses", filepath.Join(baseDir, "mock/responses.json"), "local mock tool responses")
	set.StringVar(&flags.out, "out", filepath.Join(baseDir, "artifacts"), "output directory")
	set.StringVar(&flags.now, "now", "", "UTC timestamp for reproducible runs (RFC3339)")
	return flags
}

func (flags *commonFlags) load() (model.RuleSet, model.SampleSet, model.ResponseSet, time.Time, error) {
	var rules model.RuleSet
	var samples model.SampleSet
	var responses model.ResponseSet
	if err := store.ReadJSON(flags.rules, &rules); err != nil {
		return rules, samples, responses, time.Time{}, err
	}
	var err error
	samples, err = mock.LoadSamples(flags.samples)
	if err != nil {
		return rules, samples, responses, time.Time{}, err
	}
	responses, err = mock.LoadResponses(flags.responses)
	if err != nil {
		return rules, samples, responses, time.Time{}, err
	}
	now := time.Now().UTC()
	if flags.now != "" {
		parsed, parseErr := time.Parse(time.RFC3339, flags.now)
		if parseErr != nil {
			return rules, samples, responses, time.Time{}, fmt.Errorf("parse -now: %w", parseErr)
		}
		now = parsed.UTC()
	}
	return rules, samples, responses, now, nil
}

func runCommand(args []string) error {
	set := flag.NewFlagSet("run", flag.ContinueOnError)
	flags := addCommonFlags(set, repoRoot())
	previousPath := set.String("previous", "", "previous evaluation.json for incremental reuse")
	reset := set.Bool("reset", false, "clear tool state history before running")
	if err := set.Parse(args); err != nil {
		return err
	}
	rules, samples, responses, now, err := flags.load()
	if err != nil {
		return err
	}

	if *reset {
		if err := store.ResetFile(filepath.Join(flags.out, "tool-states.jsonl")); err != nil {
			return err
		}
	}
	var previous *model.Evaluation
	var priorChanges []model.StateChange
	if *previousPath != "" {
		previous = &model.Evaluation{}
		if err := store.ReadJSON(*previousPath, previous); err != nil {
			return err
		}
	}
	priorChanges, err = store.ReadStateChanges(filepath.Join(flags.out, "tool-states.jsonl"))
	if err != nil {
		return err
	}
	result, err := runner.Run(runner.Request{
		Rules:             rules,
		Samples:           samples,
		Responses:         responses,
		Previous:          previous,
		PriorStateChanges: priorChanges,
		Now:               now,
	})
	if err != nil {
		return err
	}
	if err := writeArtifacts(flags.out, result); err != nil {
		return err
	}
	fmt.Printf("cases=%d executed=%d reused=%d parameter=%d result=%d\n",
		result.Evaluation.Summary.TotalCases,
		result.Evaluation.Run.ExecutedCases,
		result.Evaluation.Run.ReusedCases,
		result.Evaluation.Summary.ParameterScore,
		result.Evaluation.Summary.ResultScore)
	return nil
}

func demoCommand(args []string) error {
	set := flag.NewFlagSet("demo", flag.ContinueOnError)
	flags := addCommonFlags(set, repoRoot())
	baselineRulesPath := set.String("baseline-rules", filepath.Join(repoRoot(), "testdata/rules-baseline.json"), "pre-update rule versions")
	if err := set.Parse(args); err != nil {
		return err
	}
	rules, samples, responses, now, err := flags.load()
	if err != nil {
		return err
	}
	var baselineRules model.RuleSet
	if err := store.ReadJSON(*baselineRulesPath, &baselineRules); err != nil {
		return err
	}

	if err := store.ResetFile(filepath.Join(flags.out, "tool-states.jsonl")); err != nil {
		return err
	}
	baseline, err := runner.Run(runner.Request{
		Rules:     baselineRules,
		Samples:   samples,
		Responses: responses,
		Now:       now,
	})
	if err != nil {
		return err
	}
	final, err := runner.Run(runner.Request{
		Rules:             rules,
		Samples:           samples,
		Responses:         responses,
		Previous:          &baseline.Evaluation,
		PriorStateChanges: baseline.Evaluation.StateChanges,
		Now:               now,
	})
	if err != nil {
		return err
	}
	final.NewChanges = append(baseline.NewChanges, final.NewChanges...)
	if err := writeArtifacts(flags.out, final); err != nil {
		return err
	}
	fmt.Printf("baseline executed=%d; rerun executed=%d reused=%d changed=%v affected=%v\n",
		baseline.Evaluation.Run.ExecutedCases,
		final.Evaluation.Run.ExecutedCases,
		final.Evaluation.Run.ReusedCases,
		final.Evaluation.Run.ChangedRules,
		final.Evaluation.Run.AffectedCases)
	return nil
}

func pageCommand(args []string) error {
	set := flag.NewFlagSet("page", flag.ContinueOnError)
	evaluationPath := set.String("eval", filepath.Join(repoRoot(), "artifacts/evaluation.json"), "evaluation JSON")
	outPath := set.String("out", filepath.Join(repoRoot(), "artifacts/security-policy.html"), "HTML output")
	if err := set.Parse(args); err != nil {
		return err
	}
	var evaluation model.Evaluation
	if err := store.ReadJSON(*evaluationPath, &evaluation); err != nil {
		return err
	}
	if err := render.WritePolicyPage(*outPath, evaluation); err != nil {
		return err
	}
	fmt.Printf("page=%s\n", *outPath)
	return nil
}

func writeArtifacts(out string, result runner.Result) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := store.WriteJSON(filepath.Join(out, "evaluation.json"), result.Evaluation); err != nil {
		return err
	}
	parameter, resultScores := runner.ScoreFiles(result.Evaluation)
	if err := store.WriteJSON(filepath.Join(out, "parameter-scores.json"), parameter); err != nil {
		return err
	}
	if err := store.WriteJSON(filepath.Join(out, "result-scores.json"), resultScores); err != nil {
		return err
	}
	statePath := filepath.Join(out, "tool-states.jsonl")
	if err := store.EnsureFile(statePath); err != nil {
		return err
	}
	changes := make([]any, 0, len(result.NewChanges))
	for index := range result.NewChanges {
		changes = append(changes, result.NewChanges[index])
	}
	if err := store.AppendJSONL(statePath, changes); err != nil {
		return err
	}
	return render.WritePolicyPage(filepath.Join(out, "security-policy.html"), result.Evaluation)
}

func repoRoot() string {
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}
