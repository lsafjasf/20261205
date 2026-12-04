package wizard

import "strings"

// Suggestion 是本地 mock 产出的候选问题。
// 高价值问题（kind=high_value）与追问候选（kind=follow_up）都走本地 mock。
type Suggestion struct {
	ID           string
	Text         string
	WhyItMatters string
	ImpactScope  []string
	Kind         string
	Priority     int
	Triggers     []string
}

// Suggester 抽象候选问题来源；本项目只提供本地 mock 实现。
type Suggester interface {
	Suggest(requirement string, evidence []*Evidence) []Suggestion
}

// MockSuggester 是纯本地、无网络依赖的 mock 响应实现。
type MockSuggester struct {
	catalog []Suggestion
}

// NewMockSuggester 返回内置的本地 mock 候选目录。
func NewMockSuggester() *MockSuggester {
	return &MockSuggester{catalog: mockCatalog()}
}

// Suggest 用标准库字符串匹配模拟"模型响应"：
// 需求或证据命中关键词即返回对应候选，按优先级降序排列。
func (m *MockSuggester) Suggest(requirement string, evidence []*Evidence) []Suggestion {
	corpus := strings.ToLower(requirement)
	for _, item := range evidence {
		corpus += "\n" + strings.ToLower(item.Content)
	}

	var matched []Suggestion
	for _, candidate := range m.catalog {
		for _, keyword := range candidate.Triggers {
			if strings.Contains(corpus, keyword) {
				matched = append(matched, candidate)
				break
			}
		}
	}
	return matched
}

func mockCatalog() []Suggestion {
	return []Suggestion{
		{
			ID:           "hv-auth-target",
			Text:         "登录功能面向哪类用户：内部员工、C 端用户还是合作方系统？",
			WhyItMatters: "用户类型决定账号体系、注册流程和权限模型，不同答案会导向完全不同的架构。",
			ImpactScope:  []string{"账号模型", "权限设计", "接口契约"},
			Kind:         "high_value",
			Priority:     100,
			Triggers:     []string{"登录", "认证", "login", "auth"},
		},
		{
			ID:           "hv-auth-method",
			Text:         "支持哪些登录凭证：密码、短信验证码、SSO 还是第三方 OAuth？",
			WhyItMatters: "凭证类型决定需要接入的外部依赖和安全合规要求。",
			ImpactScope:  []string{"安全方案", "外部依赖", "交互流程"},
			Kind:         "high_value",
			Priority:     95,
			Triggers:     []string{"登录", "认证", "login", "auth"},
		},
		{
			ID:           "hv-security-policy",
			Text:         "失败重试、锁定策略和会话有效期有什么硬性要求？",
			WhyItMatters: "安全策略直接影响风控逻辑与审计日志的设计，事后补齐成本很高。",
			ImpactScope:  []string{"风控规则", "审计日志", "会话管理"},
			Kind:         "high_value",
			Priority:     90,
			Triggers:     []string{"登录", "安全", "认证", "security"},
		},
		{
			ID:           "hv-scale",
			Text:         "预计峰值登录 QPS 和总用户规模是多少？",
			WhyItMatters: "容量决定存储选型、缓存策略和是否需要多机房部署。",
			ImpactScope:  []string{"容量规划", "存储选型", "部署架构"},
			Kind:         "high_value",
			Priority:     80,
			Triggers:     []string{"登录", "用户", "规模", "性能"},
		},
		{
			ID:           "fu-sms-channel",
			Text:         "短信验证码走哪家供应商，是否有国内/海外分别通道？",
			WhyItMatters: "供应商影响 SDK 封装方式、失败降级和成本核算。",
			ImpactScope:  []string{"外部依赖", "降级方案", "成本预算"},
			Kind:         "follow_up",
			Priority:     60,
			Triggers:     []string{"短信", "验证码", "otp", "sms"},
		},
		{
			ID:           "fu-sso-protocol",
			Text:         "SSO 对接使用 SAML、OIDC 还是自研票据协议？",
			WhyItMatters: "协议差异决定断言校验、用户映射和登出联动的实现方式。",
			ImpactScope:  []string{"接口契约", "身份映射", "联调计划"},
			Kind:         "follow_up",
			Priority:     55,
			Triggers:     []string{"sso", "单点", "oidc", "saml"},
		},
		{
			ID:           "fu-oauth-providers",
			Text:         "第三方 OAuth 需要支持哪些平台，是否需要绑定已有账号？",
			WhyItMatters: "平台清单和账号绑定规则决定回调流程与数据表结构。",
			ImpactScope:  []string{"数据模型", "回调流程", "合规审查"},
			Kind:         "follow_up",
			Priority:     50,
			Triggers:     []string{"oauth", "第三方", "微信", "github", "google"},
		},
		{
			ID:           "fu-compliance",
			Text:         "是否需要满足等保、GDPR 等合规要求，日志保留多久？",
			WhyItMatters: "合规要求会约束日志字段、数据保留周期和加密存储方案。",
			ImpactScope:  []string{"审计日志", "数据保留", "加密存储"},
			Kind:         "follow_up",
			Priority:     45,
			Triggers:     []string{"合规", "等保", "gdpr", "审计", "日志"},
		},
	}
}
