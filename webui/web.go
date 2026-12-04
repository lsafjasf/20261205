package webui

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

//go:embed templates/*.html static/*
var embedded embed.FS

type Renderer struct {
	index  *template.Template
	review *template.Template
}

func NewRenderer() (*Renderer, error) {
	funcs := template.FuncMap{
		"formatTime": func(value any) string {
			switch typed := value.(type) {
			case time.Time:
				if typed.IsZero() {
					return "—"
				}
				return typed.Local().Format("2006-01-02 15:04:05")
			case *time.Time:
				if typed == nil || typed.IsZero() {
					return "—"
				}
				return typed.Local().Format("2006-01-02 15:04:05")
			default:
				return "—"
			}
		},
		"formatSize": func(size int64) string {
			switch {
			case size >= 1<<20:
				return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
			case size >= 1<<10:
				return fmt.Sprintf("%.1f KB", float64(size)/(1<<10))
			default:
				return fmt.Sprintf("%d B", size)
			}
		},
		"shortHash": func(value string) string {
			if len(value) > 18 {
				return value[:18] + "…"
			}
			return value
		},
		"statusLabel": statusLabel,
		"statusClass": statusClass,
		"severityLabel": func(value string) string {
			switch value {
			case "critical":
				return "严重"
			case "high":
				return "高危"
			case "medium":
				return "中危"
			case "low":
				return "低危"
			default:
				return value
			}
		},
		"reviewLabel": reviewLabel,
		"add":         func(left, right int) int { return left + right },
	}
	index, err := template.New("index.html").Funcs(funcs).ParseFS(embedded, "templates/index.html")
	if err != nil {
		return nil, err
	}
	review, err := template.New("review.html").Funcs(funcs).ParseFS(embedded, "templates/review.html")
	if err != nil {
		return nil, err
	}
	return &Renderer{index: index, review: review}, nil
}

func (r *Renderer) RenderIndex(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	return r.index.ExecuteTemplate(w, "index.html", data)
}

func (r *Renderer) RenderReview(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	return r.review.ExecuteTemplate(w, "review.html", data)
}

func StaticHandler() http.Handler {
	static, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err)
	}
	return http.StripPrefix("/static/", http.FileServer(http.FS(static)))
}

func statusLabel(conclusion, risk string) string {
	switch conclusion {
	case "safe":
		return "已放行"
	case "blocked":
		if risk == "critical" {
			return "严重阻断"
		}
		return "已阻断"
	default:
		return "扫描中"
	}
}

func statusClass(conclusion, risk string) string {
	if conclusion == "safe" {
		return "safe"
	}
	if conclusion == "blocked" {
		if risk == "critical" {
			return "critical"
		}
		return "blocked"
	}
	return "pending"
}

func reviewLabel(status string) string {
	switch status {
	case "requested":
		return "等待人工复核"
	case "approved":
		return "复核已放行"
	case "rejected":
		return "复核维持阻断"
	default:
		return "未申请复核"
	}
}

func IsSafe(conclusion string) bool {
	return strings.EqualFold(conclusion, "safe")
}
