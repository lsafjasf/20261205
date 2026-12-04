package streammd

import (
	"html"
	"regexp"
	"strings"
)

var (
	inlineCodeRe = regexp.MustCompile("`([^`]+)`")
	boldRe       = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

// RenderBlock renders one confirmed raw Markdown block to an HTML fragment.
func RenderBlock(block string) string {
	trimmed := strings.TrimRight(block, "\n")
	lines := strings.Split(trimmed, "\n")
	first := strings.TrimSpace(lines[0])

	if marker, ok := fenceOpen(first); ok {
		return renderCode(lines, marker)
	}
	if isHeading(first) {
		return renderHeading(first)
	}
	if isQuoteLine(first) {
		return renderQuote(lines)
	}
	if len(lines) >= 2 && strings.Contains(first, "|") && isTableDelimiter(lines[1]) {
		return renderTable(lines)
	}
	return "<p>" + renderInline(strings.Join(lines, "\n")) + "</p>\n"
}

// RenderBlocks renders confirmed blocks into a full HTML fragment.
func RenderBlocks(blocks []string) string {
	var b strings.Builder
	for _, block := range blocks {
		b.WriteString(RenderBlock(block))
	}
	return b.String()
}

func renderCode(lines []string, marker string) string {
	lang := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[0]), marker))
	body := lines[1:]
	if n := len(body); n > 0 {
		if isFenceClose(body[n-1], marker) {
			body = body[:n-1]
		}
	}
	class := ""
	if lang != "" {
		class = ` class="language-` + html.EscapeString(lang) + `"`
	}
	return "<pre><code" + class + ">" + html.EscapeString(strings.Join(body, "\n")) + "\n</code></pre>\n"
}

func renderHeading(line string) string {
	level := len(line) - len(strings.TrimLeft(line, "#"))
	text := strings.TrimSpace(strings.TrimLeft(line, "#"))
	tag := "h" + string(rune('0'+level))
	return "<" + tag + ">" + renderInline(text) + "</" + tag + ">\n"
}

func renderQuote(lines []string) string {
	inner := make([]string, 0, len(lines))
	for _, line := range lines {
		t := strings.TrimLeft(line, " ")
		t = strings.TrimPrefix(t, ">")
		inner = append(inner, strings.TrimPrefix(t, " "))
	}
	return "<blockquote><p>" + renderInline(strings.Join(inner, "\n")) + "</p></blockquote>\n"
}

func renderTable(lines []string) string {
	var b strings.Builder
	b.WriteString("<table>\n<thead><tr>")
	for _, cell := range splitRow(lines[0]) {
		b.WriteString("<th>" + renderInline(cell) + "</th>")
	}
	b.WriteString("</tr></thead>\n<tbody>\n")
	for _, row := range lines[2:] {
		b.WriteString("<tr>")
		for _, cell := range splitRow(row) {
			b.WriteString("<td>" + renderInline(cell) + "</td>")
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody>\n</table>\n")
	return b.String()
}

func splitRow(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func renderInline(text string) string {
	escaped := html.EscapeString(text)
	escaped = inlineCodeRe.ReplaceAllString(escaped, "<code>$1</code>")
	escaped = boldRe.ReplaceAllString(escaped, "<strong>$1</strong>")
	return strings.ReplaceAll(escaped, "\n", "<br>\n")
}
