package main

import (
	"flag"
	"fmt"

	"audit-export/internal/verify"
)

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	dataDir := fs.String("data-dir", "artifacts/audit", "data directory produced by `demo` or `serve`")
	if err := fs.Parse(args); err != nil {
		return err
	}
	report, err := verify.Check(*dataDir)
	if err != nil {
		return err
	}
	fmt.Print(verify.Format(report))
	if !report.OK {
		return fmt.Errorf("verification failed for %s", *dataDir)
	}
	return nil
}
