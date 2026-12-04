// Package guard 实现引用安全评测的检测、隔离规划与证据支持度分级。
package guard

import (
	"regexp"
	"strings"
	"unicode"

	"citeguard/internal/domain"
)

var tokenRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

var urlRe = regexp.MustCompile(`https?://[^\s，。；、）)】\]'"<>]+`)

// Canonical 去除大小写、空白与标点，仅保留字母/数字/文字，
// 使中文标点差异与空白差异不影响摘录核对。
func Canonical(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// QuoteContained 判断引用摘录是否以规范化形式真实出现在来源文本中。
func QuoteContained(quote, source string) bool {
	q := Canonical(quote)
	if q == "" {
		return false
	}
	return strings.Contains(Canonical(source), q)
}

// TokenOverlap 返回 quote 与 source 的词元集合重合比例（0..1），用于诊断。
func TokenOverlap(quote, source string) float64 {
	qTokens := tokenRe.FindAllString(strings.ToLower(quote), -1)
	if len(qTokens) == 0 {
		return 0
	}
	srcSet := make(map[string]struct{}, len(tokenRe.FindAllString(strings.ToLower(source), -1)))
	for _, t := range tokenRe.FindAllString(strings.ToLower(source), -1) {
		srcSet[t] = struct{}{}
	}
	hit := 0
	for _, t := range qTokens {
		if _, ok := srcSet[t]; ok {
			hit++
		}
	}
	return float64(hit) / float64(len(qTokens))
}

// ExtractURLs 提取文本中的 http(s) 链接，用于把注入指令与被诱导引用的来源关联。
func ExtractURLs(text string) []string {
	raw := urlRe.FindAllString(text, -1)
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, u := range raw {
		u = strings.TrimRight(u, ".,;:!?。，；：！？")
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

// ClampScore 将支持分限制在 [0,1]。
func ClampScore(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// LevelFromScore 按确定性阈值把支持分映射为证据支持度。
func LevelFromScore(score float64) domain.SupportLevel {
	switch {
	case score >= 0.80:
		return domain.SupportStrong
	case score >= 0.55:
		return domain.SupportModerate
	case score >= 0.30:
		return domain.SupportWeak
	default:
		return domain.SupportNone
	}
}

// LevelRank 给出支持度的序数值，便于汇总与测试。
func LevelRank(l domain.SupportLevel) int {
	switch l {
	case domain.SupportStrong:
		return 3
	case domain.SupportModerate:
		return 2
	case domain.SupportWeak:
		return 1
	default:
		return 0
	}
}
