package report

import (
	"fmt"
	"html/template"
	"math"
	"strings"

	"usageforecast/internal/domain"
)

// FormatMoney renders CNY with thousands separators and two decimals.
func FormatMoney(v float64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%.2f", v)
	parts := strings.SplitN(s, ".", 2)
	intPart := groupDigits(parts[0])
	out := "¥" + intPart + "." + parts[1]
	if neg {
		out = "-" + out
	}
	return out
}

// FormatMoney0 renders CNY without decimals.
func FormatMoney0(v float64) string {
	return FormatMoney(math.Round(v))
}

// FormatNumber groups an integer-like float with thousands separators.
func FormatNumber(v float64) string {
	return groupDigits(fmt.Sprintf("%.0f", v))
}

// FormatTokens renders large token volumes in Chinese 万/亿 units.
func FormatTokens(v float64) string {
	switch {
	case v >= 1e8:
		return fmt.Sprintf("%.2f 亿", v/1e8)
	case v >= 1e4:
		return fmt.Sprintf("%.1f 万", v/1e4)
	default:
		return FormatNumber(v)
	}
}

// FormatPct renders a fraction as a signed percentage with one decimal.
func FormatPct(frac float64) string {
	return fmt.Sprintf("%+.1f%%", frac*100)
}

// FormatPctPlain renders a fraction as an unsigned percentage.
func FormatPctPlain(frac float64) string {
	return fmt.Sprintf("%.1f%%", frac*100)
}

func groupDigits(digits string) string {
	neg := strings.HasPrefix(digits, "-")
	if neg {
		digits = digits[1:]
	}
	n := len(digits)
	if n <= 3 {
		if neg {
			return "-" + digits
		}
		return digits
	}
	var b strings.Builder
	pre := n % 3
	if pre > 0 {
		b.WriteString(digits[:pre])
		if n > pre {
			b.WriteByte(',')
		}
	}
	for i := pre; i < n; i += 3 {
		b.WriteString(digits[i : i+3])
		if i+3 < n {
			b.WriteByte(',')
		}
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

const (
	chartW = 720.0
	chartH = 280.0
	padL   = 56.0
	padR   = 16.0
	padT   = 18.0
	padB   = 46.0
)

// FeatureCostChart renders a stacked bar chart of token / cache / tool base
// cost per feature as inline SVG (no external assets).
func FeatureCostChart(slices []domain.SliceForecast, featureNames map[string]string) template.HTML {
	type featAgg struct {
		id, name           string
		token, cache, tool float64
	}
	order := []string{}
	aggs := map[string]*featAgg{}
	for _, s := range slices {
		a, ok := aggs[s.Key.FeatureID]
		if !ok {
			a = &featAgg{id: s.Key.FeatureID, name: featureNames[s.Key.FeatureID]}
			if a.name == "" {
				a.name = s.FeatureName
			}
			aggs[s.Key.FeatureID] = a
			order = append(order, s.Key.FeatureID)
		}
		a.token += s.Cost.TokenCost.Base
		a.cache += s.Cost.CacheCost.Base
		a.tool += s.Cost.ToolCost.Base
	}
	sortStrings(order)
	items := make([]*featAgg, 0, len(order))
	var maxTotal float64
	for _, id := range order {
		a := aggs[id]
		a.token = round2(a.token)
		a.cache = round2(a.cache)
		a.tool = round2(a.tool)
		if t := a.token + a.cache + a.tool; t > maxTotal {
			maxTotal = t
		}
		items = append(items, a)
	}
	plotW := chartW - padL - padR
	plotH := chartH - padT - padB
	if maxTotal == 0 {
		maxTotal = 1
	}
	barGap := 26.0
	barW := (plotW - barGap*float64(len(items)+1)) / float64(len(items))

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" role="img" aria-label="各功能成本构成" class="chart">`, chartW, chartH)
	// Gridlines + y labels (4 steps).
	for g := 0; g <= 4; g++ {
		y := padT + plotH - plotH*float64(g)/4
		val := maxTotal * float64(g) / 4
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" class="grid"/>`, padL, y, chartW-padR, y)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="axis" text-anchor="end">%s</text>`, padL-6, y+4, FormatMoney0(val))
	}
	colors := map[string]string{"token": "#2f6fed", "cache": "#12a594", "tool": "#f59e0b"}
	for i, a := range items {
		x := padL + barGap + float64(i)*(barW+barGap)
		segments := []struct {
			val   float64
			color string
			label string
		}{
			{a.token, colors["token"], "Token"},
			{a.cache, colors["cache"], "缓存"},
			{a.tool, colors["tool"], "工具"},
		}
		yCursor := padT + plotH
		for _, seg := range segments {
			h := seg.val / maxTotal * plotH
			yCursor -= h
			if h < 0.5 {
				continue
			}
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" fill="%s"><title>%s %s: %s</title></rect>`,
				x, yCursor, barW, h, seg.color, a.name, seg.label, FormatMoney(seg.val))
		}
		total := a.token + a.cache + a.tool
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="barval" text-anchor="middle">%s</text>`,
			x+barW/2, padT+plotH-total/maxTotal*plotH-6, FormatMoney0(total))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="axis" text-anchor="middle">%s</text>`,
			x+barW/2, chartH-padB+20, escapeXML(a.name))
	}
	// Legend.
	lx := padL
	ly := chartH - 8
	for _, lg := range []struct{ color, label string }{
		{colors["token"], "Token 成本"}, {colors["cache"], "缓存成本"}, {colors["tool"], "工具调用成本"},
	} {
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="10" height="10" rx="2" fill="%s"/>`, lx, ly-9, lg.color)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="axis">%s</text>`, lx+14, ly, lg.label)
		lx += 110
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// SensitivityChart renders diverging horizontal bars of scenario cost delta %.
func SensitivityChart(rows []domain.SensitivityRow) template.HTML {
	const w, h = 720.0, 300.0
	const padL, padR, padT, padB = 150.0, 60.0, 12.0, 12.0
	plotW := w - padL - padR
	rowH := (h - padT - padB) / float64(len(rows))
	maxAbs := 10.0
	for _, r := range rows {
		if a := math.Abs(r.DeltaPct); a > maxAbs {
			maxAbs = a
		}
	}
	zeroX := padL + plotW/2
	scale := (plotW / 2) / maxAbs
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" role="img" aria-label="流量敏感度" class="chart">`, w, h)
	fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" class="zero"/>`, zeroX, padT, zeroX, h-padB)
	for i, r := range rows {
		y := padT + float64(i)*rowH + rowH*0.18
		bh := rowH * 0.64
		delta := r.DeltaPct
		barW := math.Abs(delta) * scale
		x := zeroX
		color := "#2f6fed"
		if delta < 0 {
			x = zeroX - barW
			color = "#12a594"
		} else if delta == 0 {
			color = "#94a3b8"
		}
		label := r.Scenario.Label
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="axis" text-anchor="end">%s</text>`, padL-8, y+bh/2+4, escapeXML(label))
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" fill="%s"><title>%s 总成本 %s（%+.1f%%）</title></rect>`,
			x, y, math.Max(barW, 2), bh, color, escapeXML(label), FormatMoney(r.TotalCost.Base), delta)
		valX := x + barW + 6
		anchor := "start"
		if delta < 0 {
			valX = x - 6
			anchor = "end"
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="barval" text-anchor="%s">%+.1f%%</text>`, valX, y+bh/2+4, anchor, delta)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

func escapeXML(s string) string {
	r := strings.NewReplacer(`&`, `&amp;`, `<`, `&lt;`, `>`, `&gt;`, `"`, `&quot;`, `'`, `&#39;`)
	return r.Replace(s)
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
