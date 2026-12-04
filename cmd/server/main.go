// Command server runs the cross-device sync backend. All state lands in
// JSON files under the data directory; only the Go standard library is used.
package main

import (
	"flag"
	"log"
	"net/http"

	"crossdevicesync/internal/mockplan"
	"crossdevicesync/internal/server"
	"crossdevicesync/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "./data", "directory for sessions.json and devices.json")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	planner, err := mockplan.NewPlanner(*dataDir)
	if err != nil {
		log.Fatalf("open mock planner: %v", err)
	}

	handler := server.New(st, planner).Handler()
	log.Printf("cross-device sync server listening on %s (data dir %s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
