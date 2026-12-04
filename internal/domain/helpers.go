package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"time"
)

// ShanghaiLocation 返回 Asia/Shanghai 时区；引入 time/tzdata 保证容器内可用。
func ShanghaiLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// NowShanghai 返回上海时区当前时间。
func NowShanghai() time.Time {
	return Now().In(ShanghaiLocation())
}

// RoleRank 取角色等级；未知角色返回 0。
func RoleRank(cfg Config, roleID string) int {
	if role, ok := cfg.Roles[roleID]; ok {
		return role.Rank
	}
	return 0
}

// SafetyRank 把安全等级映射为可比较的整数。
func SafetyRank(tier string) int {
	switch strings.TrimSpace(tier) {
	case SafetyBasic:
		return 1
	case SafetyStandard:
		return 2
	case SafetyStrict:
		return 3
	default:
		return 0
	}
}

// RoundMoney 把美元金额四舍五入到 6 位小数（微美元精度），避免浮点噪声。
func RoundMoney(v float64) float64 {
	return math.Round(v*1_000_000) / 1_000_000
}

// CostOf 按单价与用量计算费用（美元），结果取整到 6 位小数。
func CostOf(price Price, usage TokenEstimate) float64 {
	cost := float64(usage.InputTokens)/1_000_000*price.InputPer1M +
		float64(usage.OutputTokens)/1_000_000*price.OutputPer1M
	return RoundMoney(cost)
}

// InputText 汇总请求中的全部文本（Prompt 加多轮消息）。
func (r ChatRequest) InputText() string {
	var b strings.Builder
	b.WriteString(r.Prompt)
	for _, m := range r.Messages {
		b.WriteString("\n")
		b.WriteString(m.Content)
	}
	return b.String()
}

// EstimateTokens 用确定性系数估算输入 token；输出 token 取请求值或模型默认值并受上限约束。
func EstimateTokens(text string, model Model, requestedOutput int) TokenEstimate {
	runes := len([]rune(text))
	coef := model.Mock.TokensPerRune
	if coef <= 0 {
		coef = 0.75
	}
	input := int(math.Ceil(float64(runes) * coef))
	if input < 1 && strings.TrimSpace(text) != "" {
		input = 1
	}
	output := requestedOutput
	if output <= 0 {
		output = model.Mock.OutputTokens
	}
	if output <= 0 {
		output = 200
	}
	if model.MaxOutput > 0 && output > model.MaxOutput {
		output = model.MaxOutput
	}
	return TokenEstimate{InputTokens: input, OutputTokens: output}
}

// ClassifySafety 用配置中的关键词做本地安全分类。
// 不采信客户端自报的 safety_class，避免调用方给自己降级。
func ClassifySafety(text string, policy SafetyPolicy) Classification {
	lower := strings.ToLower(text)
	matched := []string{}
	for _, kw := range policy.SensitiveKeywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(kw)) {
			matched = append(matched, kw)
		}
	}
	required := policy.RequireSafetyTierForSensitive
	if required == "" {
		required = SafetyStrict
	}
	if len(matched) > 0 {
		return Classification{Class: "sensitive", MatchedKeywords: matched, RequiredTier: required}
	}
	return Classification{Class: "normal", MatchedKeywords: []string{}, RequiredTier: ""}
}

// Checksum 返回配置规范化 JSON 的 SHA-256 前 12 位，用作配置内容指纹。
func Checksum(cfg Config) string {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:12]
}

// ShortChecksum 供面板展示。
func ShortChecksum(c string) string {
	if len(c) > 8 {
		return c[:8]
	}
	return c
}

// FindModel 按 ID 查找候选模型。
func FindModel(cfg Config, id string) (Model, bool) {
	for _, m := range cfg.Models {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// FindRule 按 ID 查找规则。
func FindRule(cfg Config, id string) (Rule, bool) {
	for _, r := range cfg.Rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// RuleEnabled 报告规则是否存在且启用；配置缺失时默认启用，保证安全/预算边界不被静默关闭。
func RuleEnabled(cfg Config, id string) bool {
	r, ok := FindRule(cfg, id)
	if !ok {
		return true
	}
	return r.Enabled
}
