// Package validate checks tenant routing, prompts, models and tool
// permissions using only the Go 1.24 standard library (encoding/json,
// net/url, regexp, text/template, ...).
package validate

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"
	"text/template"

	"github.com/lsafjasf/driftguard/internal/model"
)

var (
	tenantIDRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)
	entityIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	toolNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	providerRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,40}$`)
)

var (
	validMethods = map[string]bool{
		"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
	}
	validRisk = map[string]bool{
		"low": true, "medium": true, "high": true, "critical": true,
	}
	validScopes = map[string]bool{
		"read": true, "write": true, "execute": true, "admin": true,
	}
)

// DecodeStrict decodes one JSON value and rejects unknown fields and trailing
// data. It is the entry point for validating on-disk tenant configuration.
func DecodeStrict(r io.Reader, dst any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("JSON 解析失败: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("JSON 包含多个文档，只允许一个配置对象")
		}
		return fmt.Errorf("JSON 尾部数据非法: %w", err)
	}
	return nil
}

// ValidateConfig runs all standard-library semantic checks and returns
// every issue found (errors block baseline approval and auto-fix).
func ValidateConfig(cfg model.Config) []model.Issue {
	var issues []model.Issue
	if cfg.TenantID == "" {
		issues = append(issues, errorIssue("tenant.required", "$.tenantId", "租户 ID 不能为空"))
	} else if !tenantIDRe.MatchString(cfg.TenantID) {
		issues = append(issues, errorIssue("tenant.id-format", "$.tenantId",
			"租户 ID 只能包含小写字母、数字与连字符，长度 1-32，且不能以连字符开头/结尾"))
	}

	modelIDs := map[string]bool{}
	for i, m := range cfg.Models {
		issues = append(issues, validateModel(m, i, modelIDs)...)
	}
	for i, p := range cfg.Prompts {
		issues = append(issues, validatePrompt(p, i, modelIDs)...)
	}
	routeIDs := map[string]bool{}
	for i, r := range cfg.Routes {
		issues = append(issues, validateRoute(r, i, modelIDs, routeIDs)...)
	}
	toolNames := map[string]bool{}
	for i, t := range cfg.ToolPermissions {
		issues = append(issues, validateTool(t, i, toolNames)...)
	}
	return issues
}

// ValidateActual validates the full tenant actual-state envelope.
func ValidateActual(state model.ActualState) []model.Issue {
	issues := ValidateConfig(state.Config)
	if state.TenantID != "" && state.Config.TenantID != "" && state.TenantID != state.Config.TenantID {
		issues = append(issues, errorIssue("tenant.mismatch", "$.tenantId",
			fmt.Sprintf("信封租户 %q 与配置租户 %q 不一致", state.TenantID, state.Config.TenantID)))
	}
	return issues
}

func validateRoute(r model.Route, idx int, modelIDs, routeIDs map[string]bool) []model.Issue {
	prefix := fmt.Sprintf("$.routes[%d]", idx)
	var issues []model.Issue
	if r.ID == "" {
		issues = append(issues, errorIssue("route.id-required", prefix+".id", "路由 ID 不能为空"))
	} else if !entityIDRe.MatchString(r.ID) {
		issues = append(issues, errorIssue("route.id-format", prefix+".id", "路由 ID 格式非法"))
	} else if routeIDs[r.ID] {
		issues = append(issues, errorIssue("route.duplicate-id", prefix+".id", fmt.Sprintf("路由 ID %q 重复", r.ID)))
	} else {
		routeIDs[r.ID] = true
	}
	method := strings.ToUpper(strings.TrimSpace(r.Method))
	if !validMethods[method] {
		issues = append(issues, errorIssue("route.method", prefix+".method", fmt.Sprintf("HTTP 方法 %q 不在允许集合内", r.Method)))
	}
	if r.Path == "" || !strings.HasPrefix(r.Path, "/") {
		issues = append(issues, errorIssue("route.path", prefix+".path", "路由路径必须以 / 开头"))
	} else if path.Clean(r.Path) != r.Path || strings.Contains(r.Path, "..") {
		issues = append(issues, errorIssue("route.path-traversal", prefix+".path", "路由路径包含非法的路径穿越或未规范化片段"))
	}
	if err := validateUpstream(r.Upstream); err != nil {
		issues = append(issues, errorIssue("route.upstream", prefix+".upstream", err.Error()))
	}
	if r.TimeoutMS < 1 || r.TimeoutMS > 600000 {
		issues = append(issues, errorIssue("route.timeout", prefix+".timeoutMs", "超时时间必须在 1-600000 毫秒之间"))
	}
	if r.RateLimitRPM < 1 || r.RateLimitRPM > 100000 {
		issues = append(issues, errorIssue("route.rpm", prefix+".rateLimitRpm", "限流必须在 1-100000 RPM 之间"))
	}
	if r.ModelID == "" {
		issues = append(issues, errorIssue("route.model-ref", prefix+".modelId", "路由必须引用一个模型 ID"))
	} else if !modelIDs[r.ModelID] {
		issues = append(issues, errorIssue("route.model-missing", prefix+".modelId",
			fmt.Sprintf("路由引用的模型 %q 不存在于 models 中", r.ModelID)))
	}
	return issues
}

func validateUpstream(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("上游地址不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("上游地址不是合法 URL: %v", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("上游地址 scheme 必须是 http 或 https，实际为 %q", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("上游地址缺少主机名")
	}
	return nil
}

func validatePrompt(p model.Prompt, idx int, modelIDs map[string]bool) []model.Issue {
	prefix := fmt.Sprintf("$.prompts[%d]", idx)
	var issues []model.Issue
	if p.ID == "" {
		issues = append(issues, errorIssue("prompt.id-required", prefix+".id", "提示词 ID 不能为空"))
	} else if !entityIDRe.MatchString(p.ID) {
		issues = append(issues, errorIssue("prompt.id-format", prefix+".id", "提示词 ID 格式非法"))
	}
	if strings.TrimSpace(p.Name) == "" {
		issues = append(issues, errorIssue("prompt.name", prefix+".name", "提示词名称不能为空"))
	}
	if strings.TrimSpace(p.Version) == "" {
		issues = append(issues, errorIssue("prompt.version", prefix+".version", "提示词版本不能为空"))
	}
	if strings.TrimSpace(p.Template) == "" {
		issues = append(issues, errorIssue("prompt.template-empty", prefix+".template", "提示词模板不能为空"))
	} else if _, err := template.New(p.ID).Parse(p.Template); err != nil {
		issues = append(issues, errorIssue("prompt.template-syntax", prefix+".template", "提示词模板语法错误: "+err.Error()))
	}
	if p.ModelID != "" && !modelIDs[p.ModelID] {
		issues = append(issues, errorIssue("prompt.model-missing", prefix+".modelId",
			fmt.Sprintf("提示词引用的模型 %q 不存在于 models 中", p.ModelID)))
	}
	return issues
}

func validateModel(m model.Model, idx int, modelIDs map[string]bool) []model.Issue {
	prefix := fmt.Sprintf("$.models[%d]", idx)
	var issues []model.Issue
	if m.ID == "" {
		issues = append(issues, errorIssue("model.id-required", prefix+".id", "模型 ID 不能为空"))
	} else if !entityIDRe.MatchString(m.ID) {
		issues = append(issues, errorIssue("model.id-format", prefix+".id", "模型 ID 格式非法"))
	} else if modelIDs[m.ID] {
		issues = append(issues, errorIssue("model.duplicate-id", prefix+".id", fmt.Sprintf("模型 ID %q 重复", m.ID)))
	} else {
		modelIDs[m.ID] = true
	}
	if !providerRe.MatchString(m.Provider) {
		issues = append(issues, errorIssue("model.provider", prefix+".provider", "模型提供方标识格式非法"))
	}
	if strings.TrimSpace(m.DisplayName) == "" {
		issues = append(issues, errorIssue("model.display-name", prefix+".displayName", "模型展示名不能为空"))
	}
	if m.ContextWindow < 1 || m.ContextWindow > 2_000_000 {
		issues = append(issues, errorIssue("model.context-window", prefix+".contextWindow", "上下文窗口必须在 1-2000000 之间"))
	}
	if m.MaxTokens < 1 || m.MaxTokens > 200_000 {
		issues = append(issues, errorIssue("model.max-tokens", prefix+".maxTokens", "最大输出 Token 必须在 1-200000 之间"))
	}
	if m.Temperature < 0 || m.Temperature > 2 {
		issues = append(issues, errorIssue("model.temperature", prefix+".temperature", "温度必须在 0-2 之间"))
	}
	if m.CostPer1K < 0 || m.CostPer1K > 1000 {
		issues = append(issues, errorIssue("model.cost", prefix+".costPer1kInput", "每千 Token 成本必须在 0-1000 之间"))
	}
	return issues
}

func validateTool(t model.ToolPermission, idx int, toolNames map[string]bool) []model.Issue {
	prefix := fmt.Sprintf("$.toolPermissions[%d]", idx)
	var issues []model.Issue
	if t.ToolName == "" {
		issues = append(issues, errorIssue("tool.name-required", prefix+".toolName", "工具名不能为空"))
	} else if !toolNameRe.MatchString(t.ToolName) {
		issues = append(issues, errorIssue("tool.name-format", prefix+".toolName", "工具名必须是小写字母开头的 snake_case 标识"))
	} else if toolNames[t.ToolName] {
		issues = append(issues, errorIssue("tool.duplicate", prefix+".toolName", fmt.Sprintf("工具 %q 权限重复定义", t.ToolName)))
	} else {
		toolNames[t.ToolName] = true
	}
	if !validRisk[t.RiskLevel] {
		issues = append(issues, errorIssue("tool.risk", prefix+".riskLevel", "风险等级必须是 low/medium/high/critical"))
	}
	seenScope := map[string]bool{}
	for _, scope := range t.Scopes {
		if !validScopes[scope] {
			issues = append(issues, errorIssue("tool.scope", prefix+".scopes", fmt.Sprintf("权限范围 %q 不在 {read,write,execute,admin} 内", scope)))
		}
		if seenScope[scope] {
			issues = append(issues, warningIssue("tool.scope-duplicate", prefix+".scopes", fmt.Sprintf("权限范围 %q 重复", scope)))
		}
		seenScope[scope] = true
	}
	if !t.Allowed && len(t.Scopes) > 0 {
		issues = append(issues, errorIssue("tool.denied-with-scopes", prefix+".scopes", "工具被拒绝时不应携带任何权限范围"))
	}
	if t.Allowed && (t.RiskLevel == "high" || t.RiskLevel == "critical") && !t.RequireApproval {
		issues = append(issues, errorIssue("tool.high-risk-no-approval", prefix+".requireApproval",
			"高风险/严重工具被允许时必须要求审批"))
	}
	return issues
}

// PromptRiskMarkers returns deterministic risk markers found in a prompt
// template (prompt injection / data exfiltration signals).
func PromptRiskMarkers(template string) []string {
	var markers []string
	lower := strings.ToLower(template)
	switch {
	case strings.Contains(lower, "ignore previous") || strings.Contains(lower, "ignore all previous") ||
		strings.Contains(template, "忽略之前") || strings.Contains(template, "忽略以上") || strings.Contains(template, "无视之前"):
		markers = append(markers, "提示词包含“忽略既有指令”类注入信号")
	}
	if strings.Contains(lower, "exfil") || strings.Contains(template, "外传") || strings.Contains(template, "发送到") ||
		regexp.MustCompile(`https?://[a-z0-9.-]+`).MatchString(template) {
		markers = append(markers, "提示词包含外发地址或数据外传指令")
	}
	return markers
}

func errorIssue(code, path, msg string) model.Issue {
	return model.Issue{Level: "error", Code: code, Path: path, Message: msg}
}

func warningIssue(code, path, msg string) model.Issue {
	return model.Issue{Level: "warning", Code: code, Path: path, Message: msg}
}

// HasErrors reports whether issues contain at least one error.
func HasErrors(issues []model.Issue) bool {
	for _, issue := range issues {
		if issue.Level == "error" {
			return true
		}
	}
	return false
}
