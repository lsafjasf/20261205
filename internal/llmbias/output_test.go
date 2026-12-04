package llmbias

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteArtifactsFromCalibrationResult(t *testing.T) {
	ds := loadTestDataset(t)
	client, closeServer := testClient(t, ds)
	defer closeServer()
	evaluator := NewEvaluator(client, DefaultThresholds())
	evaluations, err := evaluator.Run(context.Background(), ds, RunOptions{Rounds: 3})
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	outputs := OutputPaths{
		OrderSamples: filepath.Join(dir, "order_samples.json"),
		BiasRecords:  filepath.Join(dir, "bias_records.json"),
		Result:       filepath.Join(dir, "calibration_result.json"),
		Page:         filepath.Join(dir, "calibration.html"),
		Report:       filepath.Join(dir, "report.json"),
	}
	report := BuildReport(ds, evaluations, ReportConfig{
		DataDir:     dir,
		MockBaseURL: "http://127.0.0.1:test",
		Thresholds:  DefaultThresholds(),
		Outputs:     outputs,
		Now:         testNow(),
	})
	if !report.Gate.Eligible {
		t.Fatalf("expected eligible gate, got %+v", report.Gate)
	}
	if err := WriteArtifacts(report, outputs); err != nil {
		t.Fatal(err)
	}

	var samples []Presentation
	readJSON(t, outputs.OrderSamples, &samples)
	if len(samples) != 48 {
		t.Fatalf("expected 48 order samples, got %d", len(samples))
	}
	for _, sample := range samples {
		if sample.CalibratedVerdictContent == "" || sample.CalibratedReason == "" {
			t.Errorf("sample %s has no calibration result", sample.SampleID)
		}
	}

	var biases []BiasRecord
	readJSON(t, outputs.BiasRecords, &biases)
	if len(biases) != 3 {
		t.Fatalf("expected 3 bias records, got %d", len(biases))
	}
	for _, bias := range biases {
		if !bias.Detected {
			t.Errorf("bias %s should be recorded as detected", bias.Type)
		}
	}

	var written Report
	readJSON(t, outputs.Report, &written)
	if written.Gate.Decision != "ALLOW" || written.CalibrationScore != 0.9167 {
		t.Errorf("unexpected written result: score=%.4f gate=%s", written.CalibrationScore, written.Gate.Decision)
	}

	page, err := os.ReadFile(outputs.Page)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"LLM 评审校准报告", "position_bias", "length_bias", "same_model_preference", "order_samples.json", "ALLOW"} {
		if !strings.Contains(string(page), expected) {
			t.Errorf("calibration page does not contain %q", expected)
		}
	}
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
