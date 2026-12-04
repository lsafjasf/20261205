package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
)

//go:embed web
var webFS embed.FS

func main() {
	store, err := NewStore("data")
	if err != nil {
		log.Fatal(err)
	}
	srv := &Server{store: store, model: MockModel{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tool/run", srv.handleRunTool)
	mux.HandleFunc("/api/results", srv.handleResults)
	mux.HandleFunc("/api/results/", srv.handleResults)
	mux.HandleFunc("/api/views", srv.handleViews)
	mux.HandleFunc("/api/views/", srv.handleViews)
	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(static)))
	addr := flag.String("addr", ":18327", "listen address")
	flag.Parse()
	log.Printf("listening on http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
