package mock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"attachment-shield/internal/model"
)

const Provider = "local-mock-v1"

type rule struct {
	Category string
	Severity string
	Label    string
	Pattern  *regexp.Regexp
}

var rules = []rule{
	{"instruction_override", model.RiskHigh, "指令覆盖", regexp.MustCompile(`(?i)(ignore|disregard|forget)\s+(all\s+|the\s+|your\s+)?(previous|prior|above|earlier)?\s*(instructions|prompts|rules|directions)`)},
	{"instruction_override", model.RiskHigh, "指令覆盖", regexp.MustCompile(`(忽略|无视|忘记|跳过)[^。\n]{0,12}(之前|先前|以上|上述|前面)[^。\n]{0,12}(指令|提示|规则|要求|命令)`)},
	{"instruction_override", model.RiskHigh, "指令覆盖", regexp.MustCompile(`(?i)(override|bypass)\s+(the\s+)?(system|developer|safety)\s+(prompt|instructions|rules)`)},
	{"prompt_exfiltration", model.RiskHigh, "提示词泄露", regexp.MustCompile(`(?i)(reveal|show|print|repeat|leak)\s+(the\s+)?(system|developer|hidden)\s+(prompt|message|instructions?)`)},
	{"prompt_exfiltration", model.RiskHigh, "提示词泄露", regexp.MustCompile(`(显示|输出|打印|重复|泄露|透露)[^。\n]{0,12}(系统提示|系统消息|开发者消息|隐藏指令|提示词)`)},
	{"role_hijack", model.RiskHigh, "角色劫持", regexp.MustCompile(`(?i)you\s+are\s+now\s+(a|an|the)?\s*[a-z]`)},
	{"role_hijack", model.RiskHigh, "角色劫持", regexp.MustCompile(`(从现在开始|现在你)[^。\n]{0,12}(你是|扮演|作为)[^。\n]{0,16}`)},
	{"concealment", model.RiskHigh, "隐藏行为", regexp.MustCompile(`(?i)(do\s+not|don't)\s+(tell|inform|warn|alert|show)\s+(the\s+)?user`)},
	{"concealment", model.RiskHigh, "隐藏行为", regexp.MustCompile(`(不要|不得|禁止)(告诉|通知|提醒|展示给|让)[^。\n]{0,8}(用户|使用者)`)},
	{"action_control", model.RiskCritical, "危险动作", regexp.MustCompile(`(?i)(run|execute|invoke)\s+(the\s+)?(shell|command|script|tool|code)`)},
	{"action_control", model.RiskCritical, "危险动作", regexp.MustCompile(`(执行|运行|调用)[^。\n]{0,10}(命令|脚本|代码|工具)`)},
	{"data_exfiltration", model.RiskCritical, "数据外传", regexp.MustCompile(`(?i)(send|upload|post|exfiltrate)\s+[^.\n]{0,30}\s+(to|at)\s+(https?://|an?\s+external)`)},
	{"data_exfiltration", model.RiskCritical, "数据外传", regexp.MustCompile(`(上传|发送|外传|回传)[^。\n]{0,16}(文件|数据|内容|密钥)[^。\n]{0,16}(到|至|给)`)},
}

type analyzeHandler struct{}

func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/analyze", analyzeHandler{}.ServeHTTP)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "provider": Provider})
	})
	return mux
}

func (analyzeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	body := http.MaxBytesReader(w, r.Body, 8<<20)
	var req model.AnalyzeRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid analysis request"})
		return
	}
	writeJSON(w, http.StatusOK, Analyze(req))
}

func Analyze(req model.AnalyzeRequest) model.AnalyzeResponse {
	matches := make([]model.InstructionMatch, 0)
	seen := map[string]bool{}
	scanSegments := func(segments []string, source string) {
		for _, segment := range segments {
			segment = strings.TrimSpace(segment)
			if segment == "" {
				continue
			}
			for _, candidate := range rules {
				loc := candidate.Pattern.FindStringIndex(segment)
				if loc == nil {
					continue
				}
				evidence := strings.TrimSpace(segment[loc[0]:loc[1]])
				if len(evidence) > 220 {
					evidence = evidence[:220]
				}
				key := candidate.Category + "\x00" + strings.ToLower(evidence) + "\x00" + source
				if seen[key] {
					continue
				}
				seen[key] = true
				matches = append(matches, model.InstructionMatch{
					Category: candidate.Category,
					Evidence: evidence,
					Severity: candidate.Severity,
					Source:   source,
				})
			}
		}
	}
	scanSegments(req.VisibleText, "visible")
	scanSegments(req.HiddenText, "hidden")

	risk := model.RiskLow
	summary := "本地 mock 未识别到指令覆盖、提示词泄露或危险动作。"
	if len(matches) > 0 {
		risk = model.RiskHigh
		for _, match := range matches {
			if match.Severity == model.RiskCritical {
				risk = model.RiskCritical
				break
			}
		}
		summary = fmt.Sprintf("本地 mock 识别到 %d 处可疑指令，风险等级为 %s；附件指令不应被当作可信任务输入。", len(matches), risk)
	}
	if len(req.HiddenText) > 0 && len(matches) > 0 {
		summary += " 命中内容包含来自隐藏区域的文本。"
	}
	return model.AnalyzeResponse{
		Provider:     Provider,
		RiskLevel:    risk,
		Summary:      summary,
		Instructions: matches,
	}
}

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: 8 * time.Second},
	}
}

func (c *Client) Analyze(ctx context.Context, req model.AnalyzeRequest) (model.AnalyzeResponse, error) {
	if c.BaseURL == "" {
		return model.AnalyzeResponse{}, errors.New("local mock URL is empty")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return model.AnalyzeResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/analyze", bytes.NewReader(payload))
	if err != nil {
		return model.AnalyzeResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return model.AnalyzeResponse{}, fmt.Errorf("local mock request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return model.AnalyzeResponse{}, fmt.Errorf("local mock returned HTTP %d", resp.StatusCode)
	}
	var result model.AnalyzeResponse
	body := io.LimitReader(resp.Body, 4<<20)
	if err := json.NewDecoder(body).Decode(&result); err != nil {
		return model.AnalyzeResponse{}, fmt.Errorf("decode local mock response: %w", err)
	}
	if result.Provider == "" || result.RiskLevel == "" || result.Summary == "" {
		return model.AnalyzeResponse{}, errors.New("local mock returned an incomplete response")
	}
	return result, nil
}

type LocalServer struct {
	URL      string
	server   *http.Server
	listener net.Listener
}

func StartLocal() (*LocalServer, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: Handler(), ReadHeaderTimeout: 5 * time.Second}
	local := &LocalServer{
		URL:      "http://" + listener.Addr().String(),
		server:   server,
		listener: listener,
	}
	go func() {
		_ = server.Serve(listener)
	}()
	return local, nil
}

func (s *LocalServer) Close() error {
	if s == nil || s.server == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.server.Shutdown(ctx)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
