package llmbias

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRunCLIEndToEnd(t *testing.T) {
	dataPath, err := filepath.Abs(testDatasetPath(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "calibration_report.json")
	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{
		"-data", dataPath,
		"-out", dir,
		"-report", reportPath,
		"-mock-addr", "127.0.0.1:0",
		"-rounds", "3",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("RunCLI exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatal("RunCLI produced no summary")
	}
	var report Report
	readJSON(t, reportPath, &report)
	if !report.Gate.Eligible || report.Gate.Decision != "ALLOW" {
		t.Fatalf("unexpected gate: %+v", report.Gate)
	}
	if err := CheckRequiredFiles(dir); err != nil {
		t.Fatal(err)
	}
}

func CheckRequiredFiles(dir string) error {
	for _, name := range []string{
		"order_samples.json",
		"bias_records.json",
		"calibration_result.json",
		"calibration.html",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("missing %s: %w", name, err)
		}
	}
	return nil
}
