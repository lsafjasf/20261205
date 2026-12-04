package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"

	"usageforecast/internal/api"
)

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	c := bindCommon(fs)
	addr := fs.String("addr", ":8080", "监听地址")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		*addr = fs.Arg(0)
	}
	handler := api.NewServer(c.dir, c.config)
	display := *addr
	if strings.HasPrefix(display, ":") {
		display = "localhost" + display
	}
	fmt.Printf("AI 用量预测页已启动: http://%s/\n", display)
	fmt.Printf("  页面 / ｜ JSON /api/result /api/sensitivity /api/versions /api/deviations\n")
	fmt.Printf("  数据目录 %s（页面由 %s 渲染）\n", c.dir, "data/result.json")
	return http.ListenAndServe(*addr, handler)
}
