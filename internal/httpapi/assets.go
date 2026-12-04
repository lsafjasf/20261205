package httpapi

import (
	"embed"
	"io/fs"
)

//go:embed web/*
var embeddedAssets embed.FS

func Assets() fs.FS {
	assets, err := fs.Sub(embeddedAssets, "web")
	if err != nil {
		panic(err)
	}
	return assets
}
