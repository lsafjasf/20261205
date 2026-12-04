// Package probe 用 Go 标准库对模型端点做一次真实探测，
// 计算成功率、总延迟与首 Token 延迟（TTFT），并对返回结构进行校验。
package probe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Kind 是单次探测结果的分类。
type Kind string

const (
	KindOK           Kind = "ok"               // 成功且结构符合契约
	KindRateLimited  Kind = "rate_limited"     // HTTP 429 限流样例
	KindStructural   Kind = "structural_error" // HTTP 2xx 但载荷结构不符合契约
	KindHTTPError    Kind = "http_error"       // 其他 4xx/5xx
	KindTimeout      Kind = "timeout"          // 探测超时
	KindNetworkError Kind = "network_error"    // 连接失败等网络错误
)

// Sample 是一次可核对的探测原始记录。
type Sample struct {
	Seq        int64     `json:"seq"`
	Time       time.Time `json:"time"`
	Kind       Kind      `json:"kind"`
	StatusCode int       `json:"status_code"`
	LatencyMS  float64   `json:"latency_ms"`
	TTFTMS     float64   `json:"ttft_ms,omitempty"`
	Bytes      int64     `json:"bytes"`
	Detail     string    `json:"detail,omitempty"`
}

// Config 控制探针行为。
type Config struct {
	URL     string
	Timeout time.Duration
	Client  *http.Client // 可选，测试可注入
}

// Prober 执行端点探测。
type Prober struct {
	url    string
	client *http.Client
}

// New 创建探针；Timeout 为 0 时使用 5 秒。
func New(cfg Config) *Prober {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	return &Prober{url: cfg.URL, client: client}
}

const probeBody = `{"model":"mock-model","stream":true,"messages":[{"role":"user","content":"health probe"}]}`

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func elapsedMS(start time.Time) float64 {
	return float64(time.Since(start).Microseconds()) / 1000.0
}

// Probe 执行一次探测并返回分类结果。
func (p *Prober) Probe(ctx context.Context, seq int64) Sample {
	start := time.Now()
	sample := Sample{Seq: seq, Time: start}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, strings.NewReader(probeBody))
	if err != nil {
		sample.Kind = KindNetworkError
		sample.Detail = err.Error()
		sample.LatencyMS = elapsedMS(start)
		return sample
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("X-Health-Probe", "1")
	req.Header.Set("X-Probe-Seq", strconv.FormatInt(seq, 10))

	resp, err := p.client.Do(req)
	if err != nil {
		sample.LatencyMS = elapsedMS(start)
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			sample.Kind = KindTimeout
		default:
			var netErr interface{ Timeout() bool }
			if errors.As(err, &netErr) && netErr.Timeout() {
				sample.Kind = KindTimeout
			} else {
				sample.Kind = KindNetworkError
			}
		}
		sample.Detail = err.Error()
		return sample
	}
	defer resp.Body.Close()

	sample.StatusCode = resp.StatusCode
	cr := &countingReader{r: resp.Body}

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		sample.Kind = KindRateLimited
		sample.Detail = fmt.Sprintf("HTTP 429 限流；Retry-After=%q", resp.Header.Get("Retry-After"))
		_, _ = io.Copy(io.Discard, io.LimitReader(cr, 4096))
		sample.Bytes = cr.n
		sample.LatencyMS = elapsedMS(start)
		return sample
	case resp.StatusCode >= 400:
		raw, _ := io.ReadAll(io.LimitReader(cr, 4096))
		sample.Bytes = cr.n
		sample.Kind = KindHTTPError
		sample.Detail = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncate(string(bytes.TrimSpace(raw)), 200))
		sample.LatencyMS = elapsedMS(start)
		return sample
	}

	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		p.validateSSE(cr, start, &sample)
	} else {
		p.validateJSON(cr, start, &sample)
	}
	sample.Bytes = cr.n
	sample.LatencyMS = elapsedMS(start)
	return sample
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// validateSSE 扫描 SSE 事件流：校验每个 data 载荷是合法 JSON、
// 至少包含 choices 与非空 delta.content，并记录首个 Token 的到达时间。
func (p *Prober) validateSSE(body io.Reader, start time.Time, sample *Sample) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	sawData := false
	sawChoice := false
	sawContent := false
	var malformed string

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		sawData = true
		var chunk streamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			malformed = fmt.Sprintf("SSE data 载荷不是合法 JSON: %v", err)
			continue
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		sawChoice = true
		if content := chunk.Choices[0].Delta.Content; content != "" {
			if !sawContent {
				sample.TTFTMS = elapsedMS(start)
			}
			sawContent = true
		}
	}
	if err := scanner.Err(); err != nil {
		sample.Kind = KindStructural
		sample.Detail = fmt.Sprintf("读取 SSE 流失败: %v", err)
		return
	}

	switch {
	case malformed != "":
		sample.Kind = KindStructural
		sample.Detail = malformed
	case !sawData:
		sample.Kind = KindStructural
		sample.Detail = "SSE 响应缺少 data 事件"
	case !sawChoice:
		sample.Kind = KindStructural
		sample.Detail = "SSE 载荷缺少 choices 字段，不符合聊天补全契约"
	case !sawContent:
		sample.Kind = KindStructural
		sample.Detail = "SSE 流中没有非空 choices[0].delta.content（无首 Token）"
	default:
		sample.Kind = KindOK
		sample.Detail = fmt.Sprintf("SSE 契约有效，TTFT=%.0fms", sample.TTFTMS)
	}
}

type chatCompletion struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// validateJSON 校验非流式 JSON 聊天补全响应的结构。
func (p *Prober) validateJSON(body io.Reader, start time.Time, sample *Sample) {
	raw, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		sample.Kind = KindStructural
		sample.Detail = fmt.Sprintf("读取响应体失败: %v", err)
		return
	}
	var resp chatCompletion
	if err := json.Unmarshal(raw, &resp); err != nil {
		sample.Kind = KindStructural
		sample.Detail = fmt.Sprintf("响应不是合法的 chat.completion JSON: %v", err)
		return
	}
	if len(resp.Choices) == 0 {
		sample.Kind = KindStructural
		sample.Detail = "响应缺少 choices 字段或 choices 为空（结构错误样例）"
		return
	}
	if strings.TrimSpace(resp.Choices[0].Message.Content) == "" {
		sample.Kind = KindStructural
		sample.Detail = "choices[0].message.content 为空（结构错误样例）"
		return
	}
	sample.TTFTMS = elapsedMS(start)
	sample.Kind = KindOK
	sample.Detail = fmt.Sprintf("JSON 契约有效，耗时=%.0fms", sample.TTFTMS)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
