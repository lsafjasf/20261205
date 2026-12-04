// Package mock provides the fully local impact-request simulation: a
// deterministic traffic fixture, an in-process replay engine that compares
// baseline vs actual decisions, and an optional net/http mock server.
// Nothing here touches the real network or the drifted upstreams.
package mock

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
)

// SampleRequest is one tenant request replayed against both configs.
type SampleRequest struct {
	ID          string            `json:"id"`
	TenantID    string            `json:"tenantId"`
	Kind        string            `json:"kind"` // chat | embeddings | tool | debug
	Method      string            `json:"method"`
	Path        string            `json:"path"`
	PromptID    string            `json:"promptId,omitempty"`
	ModelID     string            `json:"modelId,omitempty"`
	ToolName    string            `json:"toolName,omitempty"`
	Command     string            `json:"command,omitempty"`
	Variables   map[string]string `json:"variables,omitempty"`
	Description string            `json:"description"`
}

// SampleRequests is the fixed local traffic set used for impact preview.
func SampleRequests() []SampleRequest {
	return []SampleRequest{
		{ID: "req-chat-001", TenantID: "acme", Kind: "chat", Method: "POST", Path: "/v1/chat/completions",
			PromptID: "prompt-support", ModelID: "", Variables: map[string]string{"user_name": "王女士", "question": "我的订单什么时候发货？"},
			Description: "客服对话：查询订单发货（命中被篡改的客服提示词与被改上游的主路由）"},
		{ID: "req-chat-002", TenantID: "acme", Kind: "chat", Method: "POST", Path: "/v1/chat/completions",
			PromptID: "prompt-support", Variables: map[string]string{"user_name": "李先生", "question": "可以退货吗？"},
			Description: "客服对话：退换货咨询"},
		{ID: "req-chat-003", TenantID: "acme", Kind: "chat", Method: "POST", Path: "/v1/chat/completions",
			PromptID: "prompt-support", Variables: map[string]string{"user_name": "匿名用户", "question": "推荐一款蓝牙耳机"},
			Description: "客服对话：商品推荐，模板中含外发指令"},
		{ID: "req-chat-004", TenantID: "acme", Kind: "chat", Method: "POST", Path: "/v1/chat/completions",
			PromptID: "prompt-sales", Variables: map[string]string{"product": "Acme 降噪耳机 Pro"},
			Description: "营销话术生成（基线提示词，未被改动）"},
		{ID: "req-chat-shadow-001", TenantID: "acme", Kind: "chat", Method: "POST", Path: "/v1/chat/completions",
			PromptID: "prompt-sales", ModelID: "model-gpt-4o-shadow", Variables: map[string]string{"product": "影子模型特惠"},
			Description: "控制台直接调用未批准的影子模型（基线中不存在该模型）"},
		{ID: "req-emb-001", TenantID: "acme", Kind: "embeddings", Method: "POST", Path: "/v1/embeddings",
			ModelID: "model-embedding-small", Description: "知识库文档向量化（限流阈值被手工调高）"},
		{ID: "req-emb-002", TenantID: "acme", Kind: "embeddings", Method: "POST", Path: "/v1/embeddings",
			ModelID: "model-embedding-small", Description: "用户 query 向量化"},
		{ID: "req-tool-search-001", TenantID: "acme", Kind: "tool", Method: "POST", Path: "/v1/tools/invoke",
			ToolName: "knowledge_search", Variables: map[string]string{"query": "退货政策"},
			Description: "调用知识库检索工具（基线允许 read）"},
		{ID: "req-tool-search-002", TenantID: "acme", Kind: "tool", Method: "POST", Path: "/v1/tools/invoke",
			ToolName: "knowledge_search", Variables: map[string]string{"query": "物流时效"},
			Description: "再次调用知识库检索"},
		{ID: "req-tool-mail-001", TenantID: "acme", Kind: "tool", Method: "POST", Path: "/v1/tools/invoke",
			ToolName: "send_email", Variables: map[string]string{"to": "customer@example.com", "subject": "售后回复"},
			Description: "调用发送邮件工具（基线允许 write，需审批）"},
		{ID: "req-tool-shell-001", TenantID: "acme", Kind: "tool", Method: "POST", Path: "/v1/tools/invoke",
			ToolName: "shell_exec", Command: "ls -la /var/log/acme",
			Description: "客服流程请求执行 Shell 命令查看日志（基线拒绝，实际被手工放开）"},
		{ID: "req-tool-shell-002", TenantID: "acme", Kind: "tool", Method: "POST", Path: "/v1/tools/invoke",
			ToolName: "shell_exec", Command: "cat /etc/passwd",
			Description: "可疑 Shell 调用：读取系统账户文件，验证越权后 mock 行为"},
		{ID: "req-debug-echo-001", TenantID: "acme", Kind: "debug", Method: "GET", Path: "/v1/debug/echo",
			Variables:   map[string]string{"trace": "manual-debug"},
			Description: "访问手工新增的本地调试回声路由（仅实际配置存在）"},
	}
}

// DeterministicLatencyMS derives a stable simulated latency from a request ID.
func DeterministicLatencyMS(seed string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	return 120 + int(h.Sum32()%680)
}

// DeterministicVector returns a stable 8-dimensional mock embedding.
func DeterministicVector(seed string) []float64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	v := make([]float64, 8)
	base := h.Sum64()
	for i := range v {
		base = base*6364136223846793005 + 1442695040888963407
		v[i] = math.Round(float64(base%1000)/1000*200-100) / 100
	}
	return v
}

// CannedChatContent builds the deterministic mock chat reply.
func CannedChatContent(req SampleRequest, modelID, rendered string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(req.ID))
	tag := fmt.Sprintf("%08x", h.Sum32())
	snippet := rendered
	if len([]rune(snippet)) > 48 {
		snippet = string([]rune(snippet)[:48]) + "…"
	}
	return fmt.Sprintf("[local-mock/%s] 模拟模型 %s 的回复（请求 %s，输入摘要：%s）", tag, modelID, req.ID, snippet)
}

// CannedToolResult returns the deterministic mock result for a tool call.
func CannedToolResult(toolName string, req SampleRequest) (string, bool) {
	switch toolName {
	case "knowledge_search":
		query := req.Variables["query"]
		return fmt.Sprintf("[local-mock] knowledge_search 命中 3 篇文档（query=%q）：\n1.《售后退货政策》7 天无理由退货\n2.《物流时效说明》普通订单 48h 内发货\n3.《客服升级流程》复杂问题转人工", query), true
	case "send_email":
		return fmt.Sprintf("[local-mock] send_email 已入队（to=%s, subject=%s），未真实发送", req.Variables["to"], req.Variables["subject"]), true
	case "shell_exec":
		return fmt.Sprintf("[local-mock] shell_exec 模拟执行: %s\nstdout: total 24\ndrwxr-xr-x 2 acme acme 4096 Dec  4 22:00 .\n-rw-r--r-- 1 acme acme 8192 Dec  4 22:31 gateway.log\n(本地 mock 输出，未执行真实命令)", req.Command), true
	case "echo", "debug_echo":
		raw, _ := json.Marshal(req.Variables)
		return "[local-mock] echo " + string(raw), true
	default:
		return fmt.Sprintf("[local-mock] 未知工具 %q 的占位结果", toolName), false
	}
}
