package report

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	"entitlementsim/internal/domain"
)

type View struct {
	Result  domain.SimulationResult
	Catalog domain.Catalog
}

func funcs(catalog domain.Catalog) template.FuncMap {
	return template.FuncMap{
		"fmtTime": func(t time.Time) string { return t.Format("2006-01-02 15:04:05 MST") },
		"join":    strings.Join,
		"opName": func(op domain.Operation) string {
			switch op {
			case domain.OpUpgrade:
				return "升级预览"
			case domain.OpDowngrade:
				return "降级预览"
			case domain.OpDeactivate:
				return "停用预览"
			case domain.OpTempAuth:
				return "临时授权预览"
			default:
				return string(op)
			}
		},
		"statusName": func(status string) string {
			switch status {
			case domain.SimSimulated:
				return "待审批"
			case domain.SimApproved:
				return "已批准"
			case domain.SimRejected:
				return "已拒绝"
			default:
				return status
			}
		},
		"deltaClass": func(before, after int) string {
			switch {
			case after > before:
				return "up"
			case after < before:
				return "down"
			default:
				return ""
			}
		},
		"toolName": func(cat domain.Catalog, id string) string { return cat.ToolName(id) },
		"impactClass": func(impact string) string {
			if impact == "hardened" {
				return "tag-rm"
			}
			return "tag-flat"
		},
		"impactName": func(impact string) string {
			if impact == "hardened" {
				return "需关注"
			}
			return "不受影响"
		},
	}
}

func Render(result domain.SimulationResult, catalog domain.Catalog) ([]byte, error) {
	tmpl, err := template.New("page").Funcs(funcs(catalog)).Parse(pageTemplate)
	if err != nil {
		return nil, err
	}
	buf := &bytes.Buffer{}
	if err := tmpl.Execute(buf, View{Result: result, Catalog: catalog}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func WriteFile(path string, result domain.SimulationResult, catalog domain.Catalog) error {
	data, err := Render(result, catalog)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func DefaultPath(dataRoot, simulationID string) string {
	return filepath.Join(dataRoot, "reports", simulationID+".html")
}
