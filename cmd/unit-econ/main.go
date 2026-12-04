package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/lsafjasf/unit-econ/internal/api"
	"github.com/lsafjasf/unit-econ/internal/service"
	"github.com/lsafjasf/unit-econ/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON ledgers and snapshots")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := service.New(st)

	// Local mock generates the sample ledger and fills missing costs.
	if err := svc.SeedMockLedger(); err != nil {
		log.Fatalf("seed mock ledger: %v", err)
	}
	snap, err := svc.EnsureSnapshot()
	if err != nil {
		log.Fatalf("create initial snapshot: %v", err)
	}
	log.Printf("snapshot v%d ready with %d groups, %d estimated events, hash=%s",
		snap.Version, len(snap.Rows), snap.EstimatedCount, snap.ContentHash[:16])

	server := &http.Server{
		Addr:              *addr,
		Handler:           api.New(svc),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("unit economics service listening on %s (data dir %s)", *addr, *dataDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server: %v", err)
	}
}
