package report

import (
	"fmt"
	"strings"
)

const (
	chartWidth  = 920
	chartHeight = 280
	padLeft     = 56
	padRight    = 16
	padTop      = 20
	padBottom   = 36
)

type seriesLine struct {
	label  string
	color  string
	values []float64
}

// LineChart renders a self-contained inline SVG line chart. No external
// assets are used so the planning page works fully offline.
func LineChart(title string, labels []string, lines []seriesLine) string {
	plotW := float64(chartWidth - padLeft - padRight)
	plotH := float64(chartHeight - padTop - padBottom)

	maxV := 0.0
	for _, line := range lines {
		for _, v := range line.values {
			if v > maxV {
				maxV = v
			}
		}
	}
	if maxV <= 0 {
		maxV = 1
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" class="chart" role="img" aria-label="%s">`,
		chartWidth, chartHeight, title)

	// 横向网格线与纵轴刻度（4 等分）。
	for g := 0; g <= 4; g++ {
		y := padTop + plotH*float64(g)/4
		value := maxV * float64(4-g) / 4
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" class="grid"/>`,
			padLeft, y, chartWidth-padRight, y)
		fmt.Fprintf(&b, `<text x="%d" y="%.1f" class="axis">%s</text>`,
			padLeft-8, y+4, compactNumber(value))
	}

	n := len(labels)
	xAt := func(i int) float64 {
		if n <= 1 {
			return padLeft
		}
		return padLeft + plotW*float64(i)/float64(n-1)
	}
	yAt := func(v float64) float64 {
		return padTop + plotH*(1-v/maxV)
	}

	// 横轴时间标签（最多 8 个，避免拥挤）。
	step := 1
	if n > 8 {
		step = n / 8
	}
	for i := 0; i < n; i += step {
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="axis x">%s</text>`,
			xAt(i), chartHeight-padBottom+18, labels[i])
	}

	for _, line := range lines {
		fmt.Fprintf(&b, `<polyline fill="none" stroke="%s" stroke-width="2" points="`, line.color)
		for i, v := range line.values {
			if i > 0 {
				b.WriteString(" ")
			}
			fmt.Fprintf(&b, "%.1f,%.1f", xAt(i), yAt(v))
		}
		b.WriteString(`"/>`)
	}

	// 图例。
	legendX := padLeft
	for _, line := range lines {
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="10" height="10" fill="%s"/>`,
			legendX, 4, line.color)
		fmt.Fprintf(&b, `<text x="%d" y="13" class="legend">%s</text>`,
			legendX+14, line.label)
		legendX += 14 + len(line.label)*7 + 24
	}

	b.WriteString(`</svg>`)
	return b.String()
}

func compactNumber(v float64) string {
	switch {
	case v >= 1_000_000:
		return fmt.Sprintf("%.1fM", v/1_000_000)
	case v >= 1_000:
		return fmt.Sprintf("%.1fk", v/1_000)
	default:
		return fmt.Sprintf("%.0f", v)
	}
}
