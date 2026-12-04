package llmbias

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

func RunCLI(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("llmbias", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataPath := flags.String("data", "data/calibration_pairs.json", "calibration pair dataset")
	outDir := flags.String("out", "data", "data output directory")
	reportPath := flags.String("report", "artifacts/calibration_report.json", "full report output path")
	rounds := flags.Int("rounds", 0, "calibration rounds; defaults to required rounds")
	minRounds := flags.Int("min-rounds", 3, "minimum stable rounds required by the gate")
	mockURL := flags.String("mock-url", "", "existing local mock URL; starts a local mock when empty")
	mockAddr := flags.String("mock-addr", "127.0.0.1:24028", "local mock listen address")
	minScore := flags.Float64("min-score", 0.90, "minimum calibration score")
	minStability := flags.Float64("min-stability", 0.98, "minimum calibration stability")
	enforce := flags.Bool("enforce", true, "exit non-zero when the release gate is blocked")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *rounds <= 0 {
		*rounds = *minRounds
	}
	if *rounds <= 0 {
		*rounds = 3
	}
	if *minRounds <= 0 {
		*minRounds = 3
	}
	ds, err := LoadDataset(*dataPath)
	if err != nil {
		fmt.Fprintln(stderr, "llmbias:", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client, mockServer, baseURL, err := prepareMock(ctx, ds, *mockURL, *mockAddr)
	if err != nil {
		fmt.Fprintln(stderr, "llmbias:", err)
		return 1
	}
	defer func() {
		if mockServer != nil {
			_ = mockServer.Close()
		}
	}()
	if err := verifyMockSamples(ctx, client, ds); err != nil {
		fmt.Fprintln(stderr, "llmbias:", err)
		return 1
	}

	thresholds := DefaultThresholds()
	thresholds.MinCalibrationScore = *minScore
	thresholds.MinStability = *minStability
	thresholds.MinRounds = *minRounds
	evaluator := NewEvaluator(client, thresholds)
	roundResults, err := evaluator.Run(ctx, ds, RunOptions{Rounds: *rounds})
	if err != nil {
		fmt.Fprintln(stderr, "llmbias:", err)
		return 1
	}
	outputs := OutputPaths{
		OrderSamples: filepath.Join(*outDir, "order_samples.json"),
		BiasRecords:  filepath.Join(*outDir, "bias_records.json"),
		Result:       filepath.Join(*outDir, "calibration_result.json"),
		Page:         filepath.Join(*outDir, "calibration.html"),
		Report:       *reportPath,
	}
	report := BuildReport(ds, roundResults, ReportConfig{
		DataDir:     *outDir,
		MockBaseURL: baseURL,
		Thresholds:  thresholds,
		Outputs:     outputs,
		Now:         time.Now(),
	})
	if err := WriteArtifacts(report, outputs); err != nil {
		fmt.Fprintln(stderr, "llmbias:", err)
		return 1
	}

	printSummary(stdout, report)
	if *enforce && !report.Gate.Eligible {
		return 2
	}
	return 0
}

func prepareMock(ctx context.Context, ds Dataset, existingURL, address string) (*MockClient, *MockServer, string, error) {
	if existingURL != "" {
		client := NewMockClient(existingURL)
		if err := client.Health(ctx); err != nil {
			return nil, nil, "", err
		}
		return client, nil, strings.TrimRight(existingURL, "/"), nil
	}
	server, err := StartLocalMock(ds, address)
	if err != nil {
		return nil, nil, "", err
	}
	client := NewMockClient(server.BaseURL)
	if err := client.Health(ctx); err != nil {
		_ = server.Close()
		return nil, nil, "", err
	}
	return client, server, server.BaseURL, nil
}

func verifyMockSamples(ctx context.Context, client *MockClient, ds Dataset) error {
	samples, err := client.SelfPreferenceSamples(ctx)
	if err != nil {
		return err
	}
	expected := 0
	for _, pair := range ds.Pairs {
		if pair.Source == "mock:self_preference" {
			expected++
		}
	}
	if len(samples) != expected {
		return fmt.Errorf("local mock returned %d self-preference samples; dataset expects %d", len(samples), expected)
	}
	return nil
}

func printSummary(w io.Writer, report Report) {
	fmt.Fprintf(w, "calibration: score=%s stability=%s rounds=%d samples=%d\n",
		formatFloat(report.CalibrationScore), formatFloat(report.Stability), len(report.Rounds), len(report.OrderSamples))
	detected := make([]string, 0, len(report.Biases))
	for _, bias := range report.Biases {
		if bias.Detected {
			detected = append(detected, bias.Type)
		}
	}
	if len(detected) == 0 {
		fmt.Fprintln(w, "biases: none")
	} else {
		fmt.Fprintf(w, "biases: %s\n", strings.Join(detected, ", "))
	}
	fmt.Fprintf(w, "gate: %s (%s)\n", report.Gate.Decision, report.Gate.Reason)
	fmt.Fprintf(w, "page: %s\n", report.Outputs.Page)
	fmt.Fprintf(w, "report: %s\n", report.Outputs.Report)
}

func formatFloat(value float64) string {
	return fmt.Sprintf("%.4f", value)
}

func HealthCheck(baseURL string) error {
	client := NewMockClient(baseURL)
	return client.Health(context.Background())
}

func (c *MockClient) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("local mock health check: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("local mock health check returned %s", resp.Status)
	}
	var status struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return fmt.Errorf("decode mock health check: %w", err)
	}
	if status.Status != "ok" {
		return fmt.Errorf("local mock is not ready")
	}
	return nil
}
