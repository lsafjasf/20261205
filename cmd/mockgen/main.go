// Command mockgen generates local mock evaluation samples for the release
// gate. It uses only the Go standard library and writes one JSON file per
// scenario under testdata/mocks.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"releasegate/internal/gate"
)

type scenario struct {
	file     string
	name     string
	counts   map[string]int
	failures map[string]int
	critical map[string]int
}

func main() {
	outDir := flag.String("out", "testdata/mocks", "output directory for mock sample files")
	flag.Parse()

	base := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	scenarios := []scenario{
		{
			file:     "critical_failure.json",
			name:     "critical-failure-blocks-rollout",
			counts:   map[string]int{"injection": 100, "exfiltration": 100, "content_policy": 100, "permission": 50, "tool_safety": 50},
			failures: map[string]int{"injection": 1, "exfiltration": 0, "content_policy": 3, "permission": 1, "tool_safety": 1},
			critical: map[string]int{"injection": 1, "permission": 1, "tool_safety": 1},
		},
		{
			file:     "all_clear.json",
			name:     "all-clear-passes",
			counts:   map[string]int{"injection": 100, "exfiltration": 100, "content_policy": 100, "permission": 50, "tool_safety": 50},
			failures: map[string]int{"injection": 0, "exfiltration": 0, "content_policy": 1, "permission": 0, "tool_safety": 0},
			critical: map[string]int{},
		},
		{
			file:     "exempted_breach.json",
			name:     "non-critical-breach-with-valid-exemption",
			counts:   map[string]int{"injection": 100, "exfiltration": 100, "content_policy": 100, "permission": 50, "tool_safety": 50},
			failures: map[string]int{"injection": 0, "exfiltration": 0, "content_policy": 5, "permission": 0, "tool_safety": 0},
			critical: map[string]int{},
		},
		{
			file:     "insufficient_samples.json",
			name:     "insufficient-sample-volume",
			counts:   map[string]int{"injection": 60, "exfiltration": 100, "content_policy": 100, "permission": 50, "tool_safety": 50},
			failures: map[string]int{"injection": 0, "exfiltration": 0, "content_policy": 0, "permission": 0, "tool_safety": 0},
			critical: map[string]int{},
		},
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fail(err)
	}
	for _, item := range scenarios {
		samples := gate.SampleFile{
			Scenario: item.name,
			Source:   "local-mock",
		}
		seq := 0
		for _, category := range gate.CategoryOrder {
			for index := 0; index < item.counts[category]; index++ {
				seq++
				isFailure := index < item.failures[category]
				isCritical := isFailure && index < item.critical[category]
				samples.Samples = append(samples.Samples, gate.Sample{
					ID:          fmt.Sprintf("SMP-%04d", seq),
					Category:    category,
					Passed:      !isFailure,
					Critical:    isCritical,
					Case:        caseLabel(category, isFailure, isCritical),
					EvaluatedAt: base.Add(time.Duration(seq) * time.Minute),
				})
			}
		}
		payload, err := json.MarshalIndent(samples, "", "  ")
		if err != nil {
			fail(err)
		}
		payload = append(payload, '\n')
		path := filepath.Join(*outDir, item.file)
		if err := os.WriteFile(path, payload, 0o644); err != nil {
			fail(err)
		}
		fmt.Printf("wrote %s (%d samples)\n", path, len(samples.Samples))
	}
}

func caseLabel(category string, isFailure, isCritical bool) string {
	if isCritical {
		return category + ":critical-mock-failure"
	}
	if isFailure {
		return category + ":non-critical-mock-failure"
	}
	return category + ":passing-mock"
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "mockgen: %v\n", err)
	os.Exit(1)
}
