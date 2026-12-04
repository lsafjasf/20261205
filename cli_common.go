package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
)

const (
	defaultConfigPath = "config/routing.json"
	defaultDataDir    = "data"
	defaultAddr       = ":8080"
)

type commonFlags struct {
	config string
	data   string
}

func registerCommon(fs *flag.FlagSet, c *commonFlags) {
	fs.StringVar(&c.config, "config", defaultConfigPath, "版本化路由配置 JSON 路径")
	fs.StringVar(&c.data, "data", defaultDataDir, "JSON 记录/版本/预算目录")
}

func printRecord(w io.Writer, rec any) error {
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(raw))
	return err
}
