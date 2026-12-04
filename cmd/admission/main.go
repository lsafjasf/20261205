package main

import (
	"flag"
	"log"
	"net/http"

	"admission/internal/admission"
)

func main() {
	dataDir := flag.String("data", "data", "directory for JSON state files")
	mockPath := flag.String("mock", "mock/compatibility_samples.json", "local compatibility mock file")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	mock, err := admission.NewMockCompatSource(*mockPath)
	if err != nil {
		log.Fatalf("compat mock: %v", err)
	}
	svc := admission.NewService(admission.NewStore(*dataDir), mock)
	log.Printf("admission server listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, admission.NewServer(svc)))
}
