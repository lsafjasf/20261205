package billing

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strings"
	"time"
)

type billPageData struct {
	AccountID   string
	FromInput   string
	ToInput     string
	ToolKind    string
	ToolVersion string
	Result      string
	Bill        *Bill
	Error       string
}

type priceRulesPageData struct {
	Now   time.Time
	Rules []PriceRule
	Error string
}

var pageFuncs = template.FuncMap{
	"fen":         formatFen,
	"kindLabel":   toolKindLabel,
	"resultLabel": resultLabel,
	"dateTime":    formatDateTime,
	"dateTimePtr": formatDateTimePtr,
	"window":      formatWindow,
	"priceList":   formatPriceList,
}

var billTemplate = template.Must(template.New("bill").Funcs(pageFuncs).Parse(billPageHTML))
var priceRulesTemplate = template.Must(template.New("price-rules").Funcs(pageFuncs).Parse(priceRulesPageHTML))

func renderTemplate(w http.ResponseWriter, tmpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		http.Error(w, "render page: "+err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(buf.Bytes())
}

func formatFen(value int64) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	return fmt.Sprintf("%s¥%d.%02d", sign, value/100, value%100)
}

func formatDateTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.UTC().Format("2006-01-02 15:04 MST")
}

func formatDateTimePtr(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return formatDateTime(*value)
}

func formatWindow(rule PriceRule) string {
	from := rule.EffectiveFrom.UTC().Format("2006-01-02 15:04")
	if rule.EffectiveTo == nil {
		return from + " 起（长期有效）"
	}
	return from + " → " + rule.EffectiveTo.UTC().Format("2006-01-02 15:04")
}

func formatPriceList(prices map[CallResult]int64) string {
	results := make([]string, 0, len(prices))
	for result := range prices {
		results = append(results, string(result))
	}
	sort.Strings(results)
	parts := make([]string, 0, len(results))
	for _, result := range results {
		parts = append(parts, resultLabel(CallResult(result))+" "+formatFen(prices[CallResult(result)]))
	}
	return strings.Join(parts, "；")
}

func toolKindLabel(kind ToolKind) string {
	switch kind {
	case ToolKindBuiltin:
		return "内置"
	case ToolKindExternal:
		return "外部"
	case ToolKindCompensation:
		return "重试补偿"
	default:
		return string(kind)
	}
}

func resultLabel(result CallResult) string {
	switch result {
	case ResultSuccess:
		return "成功"
	case ResultFailure:
		return "失败"
	case ResultTimeout:
		return "超时"
	case ResultRateLimited:
		return "限流"
	default:
		if result == "" {
			return "-"
		}
		return string(result)
	}
}
