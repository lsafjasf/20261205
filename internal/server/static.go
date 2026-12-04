package server

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed static_assets
var staticFS embed.FS

// staticHandler serves the built-in review-rule page. Assets are embedded so
// the binary works regardless of the process working directory.
func staticHandler() (http.Handler, error) {
	sub, err := fs.Sub(staticFS, "static_assets")
	if err != nil {
		return nil, err
	}
	return http.FileServer(http.FS(sub)), nil
}
