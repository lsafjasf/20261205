package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"

	"promptmatrix/internal/service"
)

func printJSON(v any) error {
	enc := json.NewEncoder(flag.CommandLine.Output())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func checkCmd(rest []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	data := commonFlags(fs)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	svc, err := boot(*data)
	if err != nil {
		return err
	}
	_, report, err := svc.Snapshot()
	if err != nil {
		return err
	}
	if err := printJSON(report); err != nil {
		return err
	}
	if !report.OK {
		return errors.New("blocking pre-run issues found")
	}
	return nil
}

func runCmd(rest []string, affectedOnly bool) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	data := commonFlags(fs)
	key := fs.String("key", "", "combination key (repeatable); empty means all")
	force := fs.Bool("force", false, "overwrite manually confirmed results")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	svc, err := boot(*data)
	if err != nil {
		return err
	}
	if affectedOnly {
		_, summary, err := svc.RerunAffected("cli")
		if err != nil {
			return err
		}
		return printJSON(summary)
	}
	keys := []string{}
	if *key != "" {
		keys = append(keys, *key)
	}
	_, summary, err := svc.Run("cli", keys, *force, "run")
	if err != nil {
		if errors.Is(err, service.ErrBlocking) {
			_ = printJSON(summary)
		}
		return err
	}
	return printJSON(summary)
}

func exportCmd(rest []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	data := commonFlags(fs)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	svc, err := boot(*data)
	if err != nil {
		return err
	}
	manifest, path, err := svc.ExportPackage("cli")
	if err != nil {
		return err
	}
	fmt.Println("package written:", path)
	return printJSON(manifest)
}

func verifyCmd(rest []string) error {
	fs := flag.NewFlagSet("verify-package", flag.ContinueOnError)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("verify-package requires exactly one zip path")
	}
	report, err := service.VerifyPackage(fs.Arg(0))
	if err != nil {
		return err
	}
	if err := printJSON(report); err != nil {
		return err
	}
	if !report.OK {
		return errors.New("package verification failed")
	}
	return nil
}

func versionsCmd(rest []string) error {
	fs := flag.NewFlagSet("versions", flag.ContinueOnError)
	data := commonFlags(fs)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	svc, err := boot(*data)
	if err != nil {
		return err
	}
	versions, err := svc.Versions()
	if err != nil {
		return err
	}
	return printJSON(versions)
}

func rollbackCmd(rest []string) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	data := commonFlags(fs)
	version := fs.Int("version", 0, "target version to restore")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if *version <= 0 {
		return errors.New("-version is required and must be positive")
	}
	svc, err := boot(*data)
	if err != nil {
		return err
	}
	newVersion, err := svc.Rollback("cli", *version)
	if err != nil {
		return err
	}
	fmt.Printf("rolled back to v%d; stored as new version v%d\n", *version, newVersion)
	return nil
}

func auditCmd(rest []string) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	data := commonFlags(fs)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	svc, err := boot(*data)
	if err != nil {
		return err
	}
	events, err := svc.AuditTrail()
	if err != nil {
		return err
	}
	return printJSON(events)
}
