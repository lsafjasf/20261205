package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"costattribution/internal/mockdata"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8091", "listen address")
	flag.Parse()
	server := &http.Server{
		Addr:              *addr,
		Handler:           mockdata.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("local mock serving calls and tool fees on http://%s", *addr)
	log.Fatal(server.ListenAndServe())
}
