package main

import (
	"flag"
	"log"

	"audit-export/internal/mockdata"
)

func runMock(args []string) error {
	fs := flag.NewFlagSet("mock", flag.ContinueOnError)
	addr := fs.String("addr", envOr("MOCK_ADDR", "127.0.0.1:18091"), "mock HTTP listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	log.Printf("local anomaly-correlation mock:")
	log.Printf("  GET http://%s/healthz", *addr)
	log.Printf("  GET http://%s/mock/anomaly-samples", *addr)
	log.Printf("  GET http://%s/mock/events", *addr)
	log.Printf("  GET http://%s/mock/chains/{traceID}", *addr)
	return mockdata.RunServer(*addr)
}
