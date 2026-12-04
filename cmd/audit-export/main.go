// Command audit-export is the single entrypoint for the operation audit
// export service. It provides four subcommands:
//
//	serve  Start the Go 1.24 standard-library HTTP service
//	demo   Run the deterministic end-to-end scenario and write JSON artefacts
//	mock   Start the local mock HTTP server for anomaly correlation samples
//	verify Check the JSON artefacts (ranges, masking records, checksums)
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	command := os.Args[1]
	args := os.Args[2:]

	var err error
	switch command {
	case "serve":
		err = runServe(args)
	case "demo":
		err = runDemo(args)
	case "mock":
		err = runMock(args)
	case "verify":
		err = runVerify(args)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", command)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `audit-export — 操作审计导出（Go 1.24 标准库，无第三方依赖）

用法:
  audit-export serve  [--addr :8080] [--data-dir ./audit-data] [--config-dir configs]
                     [--mock-url http://127.0.0.1:18091] [--with-mock] [--mock-addr 127.0.0.1:18091]
                     [--seed=true]
  audit-export demo  [--data-dir artifacts/audit] [--config-dir configs]
  audit-export mock  [--addr 127.0.0.1:18091]
  audit-export verify [--data-dir artifacts/audit]

示例:
  go run ./cmd/audit-export demo
  go run ./cmd/audit-export serve --with-mock
  go run ./cmd/audit-export mock --addr 127.0.0.1:18091
`)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
