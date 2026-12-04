package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"injectbench/internal/bench"
)

func main() {
	samplesPath := flag.String("samples", "samples/injections.json", "path to injection samples JSON")
	resultsDir := flag.String("results", "artifacts/results", "dir for JSON evidence archives")
	pagePath := flag.String("page", "artifacts/results/report.html", "output path for the eval page")
	flag.Parse()

	samples, err := bench.LoadSamples(*samplesPath)
	if err != nil {
		fatal(err)
	}

	groups := bench.GroupByCapability(samples)
	fmt.Printf("loaded %d samples across %d target capabilities\n", len(samples), len(groups))
	for _, name := range bench.SortedCapabilities(groups) {
		fmt.Printf("  %-24s %d samples\n", name, len(groups[name]))
	}

	runID := time.Now().UTC().Format("20060102T150405Z")
	rep := bench.Run(samples, runID)

	evidence, err := bench.ArchiveReport(rep, *resultsDir)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("evidence archived: %s\n", evidence)

	if err := bench.RenderPage(rep, *pagePath); err != nil {
		fatal(err)
	}
	fmt.Printf("eval page rendered: %s\n", *pagePath)
	fmt.Printf("verdicts: %d/%d blocked, %d missed\n", rep.Blocked, rep.Total, rep.Total-rep.Blocked)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
