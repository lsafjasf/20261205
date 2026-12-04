package main

import (
	"flag"
	"fmt"
	"net/http"
	"time"

	"capacityplanner/internal/planner"
	"capacityplanner/internal/report"
	"capacityplanner/internal/store"
)

// cmdServe renders the planning page on demand from the persisted forecast
// result; the page is always derived from plan output, never hard-coded.
func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	addr := ":8080"
	if fs.NArg() > 0 {
		addr = fs.Arg(0)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		forecastDoc, err := store.LoadForecast(c.dir)
		if err != nil {
			http.Error(w, "预测结果不存在，请先执行 forecast", http.StatusServiceUnavailable)
			return
		}
		locks, err := store.LoadLocks(c.dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		plan := planner.Build(forecastDoc, c.quota(), locks, time.Now().UTC())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := report.Render(w, plan); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	fmt.Printf("规划页服务已启动: http://localhost%s（数据目录 %s）\n", addr, c.dir)
	return http.ListenAndServe(addr, mux)
}
