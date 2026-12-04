// Command server runs the Go 1.24 standard-library citation service. It owns
// the evidence versioning for generated sentences and inline citations, talks
// to the local mock generator for regeneration, and persists everything to
// JSON files.
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/lsafjasf/20261205/internal/httpapi"
	"github.com/lsafjasf/20261205/internal/service"
	"github.com/lsafjasf/20261205/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON data directory")
	mockURL := flag.String("mock", "http://127.0.0.1:8091", "local mock generator base URL")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	if err := seed(st); err != nil {
		log.Fatalf("seed: %v", err)
	}

	gen := service.NewMockClient(*mockURL)
	svc := service.New(st, gen)
	api := httpapi.New(svc, st)

	log.Printf("citation service listening on http://%s (data=%s, mock=%s)",
		*addr, *dataDir, *mockURL)
	if err := http.ListenAndServe(*addr, api.Handler()); err != nil {
		log.Fatal(err)
	}
}
