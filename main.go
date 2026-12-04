package main

import (
	"os"

	"llmbias/internal/llmbias"
)

func main() {
	os.Exit(llmbias.RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}
