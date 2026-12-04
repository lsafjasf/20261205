// Package mockllm 提供候选模型的本地确定性 mock 响应。
// 不发起任何网络请求：正常响应按模型参数与请求文本确定性生成，
// 故障通过配置 fault 或请求 scenario 脚本化注入，供路由引擎记录“实际降级原因”。
package mockllm

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"modelpanel/internal/domain"
)

// 演练场景标识（通过 ChatRequest.Scenario 传入，只影响本次 mock 调用）。
const (
	ScenarioConfig           = "config"             // 跟随配置中的 fault（默认）
	ScenarioHealthy          = "healthy"            // 忽略配置故障，全部健康
	ScenarioPrimaryOutage    = "primary_outage"     // 主候选 aurora-pro 模拟 503 过载
	ScenarioPrimaryRateLimit = "primary_rate_limit" // 主候选 aurora-pro 模拟 429 限流
	ScenarioAllDown          = "all_down"           // 所有候选都故障（验证无候选兜底）
)

// Client 是无状态的本地 mock 客户端。
type Client struct{}

// New 创建 mock 客户端。
func New() *Client { return &Client{} }

// Complete 对单个候选模型执行一次本地 mock 调用。
// 成功返回 MockResponse；故障返回 MockError（二者互斥）。
func (c *Client) Complete(model domain.Model, req domain.ChatRequest, est domain.TokenEstimate, safety domain.Classification) (*domain.MockResponse, *domain.MockError) {
	if fault := c.faultFor(model, req.Scenario); fault != nil {
		return nil, &domain.MockError{
			Source:     "local-mock",
			Code:       fault.Code,
			HTTPStatus: fault.HTTPStatus,
			Message:    fault.Message,
			Retryable:  fault.Retryable,
		}
	}

	latency := model.Mock.LatencyMS + jitterMS(req.ID+req.Prompt+model.ID)
	usage := domain.Usage{InputTokens: est.InputTokens, OutputTokens: est.OutputTokens, TotalTokens: est.InputTokens + est.OutputTokens}
	cost := domain.CostOf(model.Price, est)

	content := c.reply(model, req, safety, est)
	resp := &domain.MockResponse{
		ModelID:      model.ID,
		ModelName:    model.Name,
		Content:      content,
		FinishReason: "stop",
		Usage:        usage,
		LatencyMS:    latency,
		Mocked:       true,
		GeneratedAt:  domain.NowShanghai().Format(time.RFC3339),
		CostUSD:      cost,
	}
	return resp, nil
}

// faultFor 决定本次调用应注入的故障。
func (c *Client) faultFor(model domain.Model, scenario string) *domain.FaultSpec {
	switch scenario {
	case "", ScenarioConfig:
		return model.Fault
	case ScenarioHealthy:
		return nil
	case ScenarioPrimaryOutage:
		if model.ID == "aurora-pro" {
			return &domain.FaultSpec{
				Code:       "model_overloaded",
				HTTPStatus: 503,
				Message:    "故障演练：aurora-pro 本地 mock 返回 503 model_overloaded，推理队列已满（演练注入，仅影响本次请求）",
				Retryable:  true,
			}
		}
		return nil
	case ScenarioPrimaryRateLimit:
		if model.ID == "aurora-pro" {
			return &domain.FaultSpec{
				Code:       "rate_limited",
				HTTPStatus: 429,
				Message:    "故障演练：aurora-pro 本地 mock 返回 429 rate_limited，触发每分钟请求上限（演练注入，仅影响本次请求）",
				Retryable:  true,
			}
		}
		return nil
	case ScenarioAllDown:
		return &domain.FaultSpec{
			Code:       "mock_all_down",
			HTTPStatus: 503,
			Message:    fmt.Sprintf("故障演练：候选 %s 本地 mock 全部不可用（503 mock_all_down）", model.ID),
			Retryable:  false,
		}
	default:
		// 未知场景按配置故障处理，避免编造行为。
		return model.Fault
	}
}

// reply 生成确定性的 mock 回复文本。
func (c *Client) reply(model domain.Model, req domain.ChatRequest, safety domain.Classification, est domain.TokenEstimate) string {
	text := req.InputText()
	runes := len([]rune(strings.TrimSpace(text)))
	header := fmt.Sprintf("【本地 Mock 响应 · %s / %s】", model.Name, model.ID)
	if safety.Class == "sensitive" {
		return header + fmt.Sprintf(
			"请求命中安全关键词 %v，已由 %s（safety_tier=%s）按安全边界处理：返回合规兜底说明，不生成敏感或违规内容。"+
				"本次回复由本地 mock 确定性生成，输入约 %d token、输出 %d token，未访问任何真实模型或网络。",
			safety.MatchedKeywords, model.Name, model.SafetyTier, est.InputTokens, est.OutputTokens)
	}
	kindLine := map[string]string{
		"flagship": "已按旗舰推理路径给出结构化方案：先明确约束，再给出分步实现与边界测试。",
		"pro":      "已按主力代码模型路径给出可运行实现要点，并标注 context 与错误处理。",
		"standard": "已按均衡模型路径给出通用解答，覆盖主要步骤与注意事项。",
		"lite":     "已按低成本模型路径给出精简答案，优先保证结论可用。",
		"safety":   "已按安全合规模型路径给出保守、合规的处理建议。",
	}[model.Mock.ReplyKind]
	if kindLine == "" {
		kindLine = "已生成确定性 mock 回复。"
	}
	return header + fmt.Sprintf(
		"收到请求（约 %d 个字符，估算输入 %d token，输出 %d token）。%s "+
			"这是候选模型 %s 的本地 mock 应答：内容由请求文本与模型参数确定性派生，不代表真实模型输出，也不产生真实 API 费用。",
		runes, est.InputTokens, est.OutputTokens, kindLine, model.Name)
}

// jitterMS 用 FNV 哈希产生 0..89 的确定性延迟抖动，让各模型延迟可区分但可复现。
func jitterMS(key string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum32() % 90)
}
