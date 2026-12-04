package main

import "net/http"

// httpListenAndServe is indented so tests can swap the server entry point.
var httpListenAndServe = func(addr string, handler http.Handler) error {
	return http.ListenAndServe(addr, handler)
}
