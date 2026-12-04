package web

import "embed"

// Templates holds the parsed-source HTML templates via std-library embed.
//
//go:embed all:templates
var Templates embed.FS
