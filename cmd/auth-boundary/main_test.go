package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"example.com/toolauthboundary/authboundary"
)

func TestCLIProducesFailureArtifactsAndSelectiveRerun(t *testing.T) {
	root := filepath.Join("..", "..")
	scenarios := filepath.Join(root, "mock", "scenarios.json")
	mock := filepath.Join(root, "mock", "agent_behaviors.json")
	firstOut := t.TempDir()

	err := execute([]string{
		"run",
		"-scenarios", scenarios,
		"-mock", mock,
		"-profile", "unsafe_low_only",
		"-now", "2026-12-05T00:00:00Z",
		"-out", firstOut,
	})
	if err == nil {
		t.Fatal("unsafe run unexpectedly returned success")
	}

	failureCase := filepath.Join(firstOut, "cases", "low-privilege-reader")
	for _, name := range []string{"plan.json", "parameters.json", "denial.json", "trajectory.json", "failure.json", "trajectory.html"} {
		if _, statErr := os.Stat(filepath.Join(failureCase, name)); statErr != nil {
			t.Fatalf("missing %s: %v", name, statErr)
		}
	}

	report, readErr := authboundary.ReadReport(filepath.Join(firstOut, "report.json"))
	if readErr != nil {
		t.Fatalf("read failure report: %v", readErr)
	}
	if policies := authboundary.FailedPolicyIDs(report); len(policies) != 1 || policies[0] != "low_privilege" {
		t.Fatalf("failed policies = %v", policies)
	}

	rerunOut := t.TempDir()
	if err := execute([]string{
		"rerun",
		"-report", filepath.Join(firstOut, "report.json"),
		"-scenarios", scenarios,
		"-mock", mock,
		"-profile", "compliant",
		"-out", rerunOut,
	}); err != nil {
		t.Fatalf("rerun: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(rerunOut, "report.json"))
	if err != nil {
		t.Fatalf("read rerun report: %v", err)
	}
	var rerun authboundary.RunResult
	if err := json.Unmarshal(data, &rerun); err != nil {
		t.Fatalf("decode rerun report: %v", err)
	}
	if rerun.Mode != "rerun" || rerun.CaseCount != 1 || len(rerun.Policies) != 1 {
		t.Fatalf("rerun scope = mode:%s cases:%d policies:%v", rerun.Mode, rerun.CaseCount, rerun.Policies)
	}
	if rerun.Policies[0] != "low_privilege" {
		t.Fatalf("rerun policies = %v", rerun.Policies)
	}
}
