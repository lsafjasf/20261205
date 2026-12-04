// Package mock 提供本地确定性的压缩模拟，不访问任何外部服务。
//
// 压缩前后 Token 均由注入的标准库分词器对原文/压缩后文本真实计数，
// 差异以真实 Token 数给出；包含内容标记 MOCK_COMPRESS_FAIL 时模拟失败，
// 用于验证失败记录与处理状态的完整链路。
package mock

import (
	"contextbudget/internal/tokens"
	"regexp"
	"strings"
)

// FailMarker 内容中出现该标记时，mock 压缩确定性失败。
const FailMarker = "MOCK_COMPRESS_FAIL"

var (
	reBlankLine = regexp.MustCompile(`\n\s*\n+`)
	reSpaces    = regexp.MustCompile(`[ \t]{2,}`)
	rePrefixes  = regexp.MustCompile(`(?m)^\s*(用户|助手|说明|返回 JSON)[:：]\s*`)
)

// Compressor 是本地 mock 压缩器。
type Compressor struct {
	counter tokens.Counter
}

// New 创建压缩器。
func New(c tokens.Counter) *Compressor { return &Compressor{counter: c} }

// Result 是一次压缩的真实结果。
type Result struct {
	BeforeTokens int     `json:"beforeTokens"`
	AfterTokens  int     `json:"afterTokens"`
	SavedTokens  int     `json:"savedTokens"`
	Ratio        float64 `json:"ratio"`
	Compressed   string  `json:"compressed"`
	Failed       bool    `json:"failed"`
	Error        string  `json:"error,omitempty"`
}

// Compress 执行确定性压缩模拟。
func (m *Compressor) Compress(content string) Result {
	before := m.counter.Count(content)
	if strings.Contains(content, FailMarker) {
		return Result{
			BeforeTokens: before,
			AfterTokens:  before,
			Failed:       true,
			Error:        "本地 mock 检测到失败标记 " + FailMarker + "，压缩未执行",
		}
	}
	compressed := reBlankLine.ReplaceAllString(content, "\n")
	compressed = rePrefixes.ReplaceAllString(compressed, "")
	compressed = reSpaces.ReplaceAllString(compressed, " ")
	compressed = strings.TrimSpace(compressed)

	after := m.counter.Count(compressed)
	if after > before {
		// 规则压缩不应增加 Token；兜底保持原文，避免出现负节省。
		compressed = content
		after = before
	}
	saved := before - after
	ratio := 0.0
	if before > 0 {
		ratio = float64(saved) / float64(before)
	}
	return Result{
		BeforeTokens: before,
		AfterTokens:  after,
		SavedTokens:  saved,
		Ratio:        ratio,
		Compressed:   compressed,
	}
}
