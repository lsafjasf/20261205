// Command aireview serves the AI feature access review page and its API.
// It uses only the Go standard library (Go 1.24).
package main

import (
	"log"
	"net/http"
)

func main() {
	store, err := OpenStore("data/store.json")
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	srv := NewServer(store)

	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8091"
	log.Printf("AI access review service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
