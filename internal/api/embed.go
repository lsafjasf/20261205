package api

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web/*
var webFS embed.FS

// registerDashboard serves the embedded unit-economics page at "/".
func (h *Handler) registerDashboard() {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	h.mux.Handle("GET /", http.FileServerFS(sub))
}
