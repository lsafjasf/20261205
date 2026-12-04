// Command releasegate runs the safety release gate over local mock samples
// and emits the gate result as JSON plus an HTML release page.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"releasegate/internal/gate"
)

func main() {
	policyPath := flag.String("policy", "config/policy.json", "path to the per-category sample and threshold policy")
	exemptionsPath := flag.String("exemptions", "config/exemptions.json", "path to owner-bound exemption records")
	samplesPath := flag.String("samples", "", "path to local mock evaluation samples (required)")
	jsonOut := flag.String("json-out", "out/result.json", "path for the JSON gate result")
	htmlOut := flag.String("html-out", "out/release.html", "path for the HTML release page")
	nowArg := flag.String("now", "", "override current time (RFC3339), useful for testing expiry")
	flag.Parse()

	if *samplesPath == "" {
		fmt.Fprintln(os.Stderr, "releasegate: -samples is required")
		os.Exit(2)
	}

	now := time.Now()
	if *nowArg != "" {
		parsed, err := time.Parse(time.RFC3339, *nowArg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "releasegate: invalid -now value: %v\n", err)
			os.Exit(2)
		}
		now = parsed
	}

	policy, err := gate.LoadPolicy(*policyPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "releasegate: %v\n", err)
		os.Exit(2)
	}
	exemptions, err := gate.LoadExemptions(*exemptionsPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "releasegate: %v\n", err)
		os.Exit(2)
	}
	samples, err := gate.LoadSamples(*samplesPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "releasegate: %v\n", err)
		os.Exit(2)
	}

	report, err := gate.Evaluate(policy, exemptions, samples, now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "releasegate: %v\n", err)
		os.Exit(2)
	}
	if err := gate.WriteJSON(report, *jsonOut); err != nil {
		fmt.Fprintf(os.Stderr, "releasegate: %v\n", err)
		os.Exit(2)
	}
	if err := gate.WriteHTML(report, *htmlOut); err != nil {
		fmt.Fprintf(os.Stderr, "releasegate: %v\n", err)
		os.Exit(2)
	}

	fmt.Printf("decision=%s scenario=%q json=%s html=%s\n",
		report.Decision, report.Scenario, *jsonOut, *htmlOut)
	if report.Decision == gate.DecisionBlocked {
		os.Exit(1)
	}
}
