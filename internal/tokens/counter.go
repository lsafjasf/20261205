// Package tokens 提供确定性的 Token 计数实现。
//
// Go 1.24 标准库不包含任何模型原生 BPE 分词器，因此这里基于标准库
// (unicode、unicode/utf8、regexp) 实现一套固定规则的启发式分词器，
// 规则对所有调用方完全一致、可复现，页面与接口展示的 "真实 Token"
// 即指该分词器对原文实际计数得到的值（而非任何显示比例的换算值）。
package tokens

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Counter 使用固定规则统计文本占用的 Token 数。
type Counter struct{}

// New 返回一个标准库分词器实例。
func New() Counter { return Counter{} }

// Engine 描述当前生效的计算规则，随接口返回给前端，避免黑盒展示。
type Engine struct {
	Kind        string `json:"kind"`
	GoVersion   string `json:"goVersion"`
	Description string `json:"description"`
}

// EngineInfo 返回计算引擎元信息。
func (Counter) EngineInfo() Engine {
	return Engine{
		Kind:      "stdlib-heuristic-v1",
		GoVersion: "go1.24",
		Description: "Go 标准库确定性分词：每个 CJK 汉字记 1 token；" +
			"拉丁/数字串按驼峰与下划线拆词，每 4 字符计 1 token（不足按 1）；" +
			"连续空白记 1；连续相同标点/符号各记 1；emoji 每个记 1。",
	}
}

var (
	reWord     = regexp.MustCompile(`[A-Za-z0-9]+`)
	reSpace    = regexp.MustCompile(`\s+`)
	reCJK      = regexp.MustCompile(`\p{Han}`)
	reEmoji    = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{2600}-\x{27BF}\x{2190}-\x{21FF}\x{2B00}-\x{2BFF}]`)
	rePunct    = regexp.MustCompile(`\p{P}`)
	reSymbol   = regexp.MustCompile(`\p{S}`)
	splitCamel = regexp.MustCompile(`[A-Z]+[a-z]*|[a-z]+|[0-9]+`)
)

// Count 返回文本的 Token 总数，空文本为 0。
func (c Counter) Count(text string) int {
	if text == "" {
		return 0
	}
	var total int
	for _, tok := range c.Tokenize(text) {
		total += tok.Count
	}
	return total
}

// Span 描述一个被切分出的片段及其计费 Token 数。
type Span struct {
	Text  string `json:"text"`
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// Tokenize 按规则切分文本，返回每个片段的明细，Count 之和等于 Count(text)。
func (Counter) Tokenize(text string) []Span {
	spans := make([]Span, 0, len(text)/4+1)
	i := 0
	for i < len(text) {
		r, size := utf8.DecodeRuneInString(text[i:])
		rest := text[i:]
		switch {
		case isSpace(r):
			loc := reSpace.FindStringIndex(rest)
			n := size
			if loc != nil && loc[0] == 0 {
				n = loc[1]
			}
			spans = append(spans, Span{Text: text[i : i+n], Kind: "space", Count: 1})
			i += n
		case reCJK.MatchString(string(r)):
			spans = append(spans, Span{Text: string(r), Kind: "han", Count: 1})
			i += size
		case isWordStart(r):
			loc := reWord.FindStringIndex(rest)
			n := size
			if loc != nil && loc[0] == 0 {
				n = loc[1]
			}
			word := text[i : i+n]
			for _, part := range splitCamel.FindAllString(word, -1) {
				spans = append(spans, Span{
					Text:  strings.ToLower(part),
					Kind:  "word",
					Count: wordTokens(part),
				})
			}
			i += n
		case reEmoji.MatchString(string(r)):
			spans = append(spans, Span{Text: string(r), Kind: "emoji", Count: 1})
			i += size
		case rePunct.MatchString(string(r)):
			n := runLengthSameRune(rest, r)
			spans = append(spans, Span{Text: text[i : i+n], Kind: "punct", Count: 1})
			i += n
		case reSymbol.MatchString(string(r)):
			n := runLengthSameRune(rest, r)
			spans = append(spans, Span{Text: text[i : i+n], Kind: "symbol", Count: 1})
			i += n
		default:
			// 其它未归类字符（控制字符等）每个记 1，保证总数不被静默吞掉。
			spans = append(spans, Span{Text: string(r), Kind: "other", Count: 1})
			i += size
		}
	}
	return spans
}

func isSpace(r rune) bool { return unicode.IsSpace(r) }

func isWordStart(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func runLengthSameRune(s string, want rune) int {
	n := 0
	for _, r := range s {
		if r != want {
			break
		}
		n += utf8.RuneLen(r)
	}
	if n == 0 {
		_, size := utf8.DecodeRuneInString(s)
		return size
	}
	return n
}

// wordTokens 按每 4 字符 1 token 计费，不足 4 字符仍至少 1 token。
func wordTokens(word string) int {
	if word == "" {
		return 0
	}
	n := utf8.RuneCountInString(word)
	if n <= 4 {
		return 1
	}
	return (n + 3) / 4
}
