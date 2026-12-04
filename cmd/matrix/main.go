// Command matrix runs the prompt scenario matrix editor as an HTTP service
// and exposes CLI helpers for runs, exports, verification and rollback.
package main

import (
	"flag"
	"fmt"
	"os"

	"promptmatrix/internal/mock"
	"promptmatrix/internal/service"
	"promptmatrix/internal/store"
	"promptmatrix/internal/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "matrix:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("subcommand required")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "serve":
		return serveCmd(rest)
	case "check":
		return checkCmd(rest)
	case "run":
		return runCmd(rest, false)
	case "rerun-affected":
		return runCmd(rest, true)
	case "export":
		return exportCmd(rest)
	case "verify-package":
		return verifyCmd(rest)
	case "rollback":
		return rollbackCmd(rest)
	case "versions":
		return versionsCmd(rest)
	case "audit":
		return auditCmd(rest)
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q", cmd)
	}
}

func boot(dataDir string) (*service.Service, error) {
	st, _, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	mp, err := mock.New(st.OverridesPath())
	if err != nil {
		return nil, err
	}
	svc := service.New(st, mp)
	if err := svc.SeedIfEmpty(); err != nil {
		return nil, err
	}
	return svc, nil
}

func commonFlags(fs *flag.FlagSet) *string {
	return fs.String("data", "./data", "directory holding matrix.json and versions")
}

func usage() {
	fmt.Print(`matrix - prompt scenario matrix editor

Usage:
  matrix serve [-addr :8080] [-data ./data]
  matrix check [-data ./data]
  matrix run [-data ./data] [-key input|lang|model]... [-force]
  matrix rerun-affected [-data ./data]
  matrix export [-data ./data]
  matrix verify-package <file.zip>
  matrix versions [-data ./data]
  matrix rollback -version N [-data ./data]
  matrix audit [-data ./data]

All responses come from the built-in local mock; no network calls are made.
`)
}

func serveCmd(rest []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", ":8080", "listen address")
	data := fs.String("data", "./data", "data directory")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	svc, err := boot(*data)
	if err != nil {
		return err
	}
	fmt.Printf("scenario matrix editor listening on http://localhost%s\n", *addr)
	return httpListenAndServe(*addr, web.New(svc))
}
