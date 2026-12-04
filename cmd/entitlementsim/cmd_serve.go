package main

import (
	"flag"
	"fmt"
	"net/http"
	"strings"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/report"
	"entitlementsim/internal/store"
)

func renderReport(st *store.Store, cat domain.Catalog, result domain.SimulationResult, path string) error {
	if err := report.WriteFile(path, result, cat); err != nil {
		return err
	}
	fmt.Printf("模拟页已输出: %s\n", path)
	return nil
}

func cmdServe(st *store.Store, cat domain.Catalog, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "监听地址")
	if err := fs.Parse(args); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		results, err := st.ListSimulations()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>权益模拟列表</title></head><body style=\"font-family:sans-serif\"><h2>模拟结果列表</h2><ul>")
		if len(results) == 0 {
			fmt.Fprint(w, "<li>暂无模拟结果</li>")
		}
		for _, result := range results {
			fmt.Fprintf(w, `<li><a href="/sim/%s">%s</a> — %s — %s</li>`,
				result.ID, result.ID, opName(result.Operation), result.Status)
		}
		fmt.Fprint(w, "</ul></body></html>")
	})
	mux.HandleFunc("GET /sim/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		id = strings.TrimSuffix(id, ".html")
		result, err := st.LoadSimulation(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		data, err := report.Render(result, cat)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})
	fmt.Printf("模拟页服务已启动: http://%s/\n", *addr)
	return http.ListenAndServe(*addr, mux)
}
