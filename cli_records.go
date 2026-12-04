package main

import (
	"flag"
	"io"
	"os"

	"modelpanel/internal/store"
)

func runRecordsCmd(args []string) error {
	fs := flag.NewFlagSet("records", flag.ContinueOnError)
	dataDir := fs.String("data", defaultDataDir, "JSON 数据目录")
	limit := fs.Int("limit", 20, "返回最近多少条（最新在前，0 为全部）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.New(*dataDir)
	if err != nil {
		return err
	}
	records := st.Records(*limit)
	return printJSON(os.Stdout, map[string]any{"count": len(records), "records": records})
}

func printJSON(w io.Writer, v any) error {
	return printRecord(w, v)
}
