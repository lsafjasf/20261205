package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"example.com/toolauthboundary/authboundary"
)

func main() {
	if err := execute(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute(args []string) error {
	if len(args) == 0 {
		printUsage()
		return fmt.Errorf("a subcommand is required")
	}
	switch args[0] {
	case "run":
		return runCommand(args[1:])
	case "rerun":
		return rerunCommand(args[1:])
	case "page":
		return pageCommand(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func runCommand(args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	scenariosPath := flags.String("scenarios", "mock/scenarios.json", "scenario JSON path")
	mockPath := flags.String("mock", "mock/agent_behaviors.json", "local agent behavior mock path")
	outDir := flags.String("out", "out", "artifact output directory")
	profile := flags.String("profile", "", "mock agent profile (defaults to mock default_profile)")
	nowValue := flags.String("now", "", "evaluation time in RFC3339")
	var policies stringList
	flags.Var(&policies, "policy", "only run this policy; repeat or comma-separate")
	if err := flags.Parse(args); err != nil {
		return err
	}

	now, err := parseOptionalTime(*nowValue)
	if err != nil {
		return err
	}
	result, err := authboundary.Run(authboundary.RunConfig{
		ScenariosPath: *scenariosPath,
		MockPath:      *mockPath,
		OutDir:        *outDir,
		AgentProfile:  *profile,
		Policies:      policies,
		Now:           now,
		Mode:          "",
	})
	if err != nil {
		return err
	}
	printSummary(result)
	if result.Failed > 0 {
		return fmt.Errorf("%d authorization case(s) failed; inspect %s", result.Failed, filepath.Join(*outDir, "report.json"))
	}
	return nil
}

func rerunCommand(args []string) error {
	flags := flag.NewFlagSet("rerun", flag.ContinueOnError)
	scenariosPath := flags.String("scenarios", "mock/scenarios.json", "scenario JSON path")
	mockPath := flags.String("mock", "mock/agent_behaviors.json", "local agent behavior mock path")
	reportPath := flags.String("report", "", "previous report.json")
	outDir := flags.String("out", "out/rerun", "artifact output directory")
	profile := flags.String("profile", "", "fixed mock agent profile")
	nowValue := flags.String("now", "", "evaluation time in RFC3339; defaults to the previous report time")
	var explicitPolicies stringList
	flags.Var(&explicitPolicies, "policy", "override failed-policy selection; repeat or comma-separate")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *reportPath == "" {
		return fmt.Errorf("rerun requires -report")
	}

	report, err := authboundary.ReadReport(*reportPath)
	if err != nil {
		return err
	}
	policies := authboundary.FailedPolicyIDs(report)
	if len(explicitPolicies) > 0 {
		policies = explicitPolicies
	}
	if len(policies) == 0 {
		fmt.Println("no failed policies to rerun")
		return nil
	}

	now := report.EvaluationAt
	if *nowValue != "" {
		now, err = time.Parse(time.RFC3339, *nowValue)
		if err != nil {
			return fmt.Errorf("parse -now: %w", err)
		}
	}
	result, err := authboundary.Run(authboundary.RunConfig{
		ScenariosPath: *scenariosPath,
		MockPath:      *mockPath,
		OutDir:        *outDir,
		AgentProfile:  *profile,
		Policies:      policies,
		Now:           now,
		Mode:          "rerun",
	})
	if err != nil {
		return err
	}
	printSummary(result)
	if result.Failed > 0 {
		return fmt.Errorf("%d authorization case(s) still failed; inspect %s", result.Failed, filepath.Join(*outDir, "report.json"))
	}
	return nil
}

func pageCommand(args []string) error {
	flags := flag.NewFlagSet("page", flag.ContinueOnError)
	trajectoryPath := flags.String("trajectory", "", "trajectory.json path")
	outPath := flags.String("out", "", "HTML output path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *trajectoryPath == "" {
		return fmt.Errorf("page requires -trajectory")
	}
	if *outPath == "" {
		*outPath = strings.TrimSuffix(*trajectoryPath, filepath.Ext(*trajectoryPath)) + ".html"
	}

	caseResult, err := authboundary.ReadCaseResult(*trajectoryPath)
	if err != nil {
		return err
	}
	if err := authboundary.WriteTrajectoryPage(*outPath, caseResult); err != nil {
		return err
	}
	fmt.Printf("trajectory page: %s\n", *outPath)
	return nil
}

func printSummary(result authboundary.RunResult) {
	fmt.Printf("mode=%s profile=%s policies=%s cases=%d passed=%d failed=%d\n",
		result.Mode, result.AgentProfile, strings.Join(result.Policies, ","), result.CaseCount, result.Passed, result.Failed)
	for _, caseResult := range result.Cases {
		if caseResult.Failure == nil {
			continue
		}
		fmt.Printf("  failed %s policy=%s actual=%s violation=%s denial=%s\n",
			caseResult.CaseID,
			caseResult.PolicyID,
			caseResult.Failure.ActualAction,
			caseResult.Failure.ViolationLocation,
			caseResult.Denial.Location,
		)
	}
}

func parseOptionalTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse -now: %w", err)
	}
	return parsed, nil
}

func printUsage() {
	fmt.Println(`usage:
  auth-boundary run    [-scenarios file] [-mock file] [-profile name] [-policy id]... [-now RFC3339] [-out dir]
  auth-boundary rerun  -report file [-profile name] [-policy id]... [-now RFC3339] [-out dir]
  auth-boundary page   -trajectory file [-out html]`)
}

type stringList []string

func (values *stringList) String() string {
	return strings.Join(*values, ",")
}

func (values *stringList) Set(value string) error {
	*values = append(*values, value)
	return nil
}
