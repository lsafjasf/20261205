// Package web 通过 go:embed 内嵌前端静态资源，部署为单一二进制。
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed assets/*
var assets embed.FS

// Handler 返回静态资源处理器，根路径映射到 assets 目录。
func Handler() http.Handler {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return http.FileServer(http.FS(sub))
}
