package mock

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"

	"github.com/lsafjasf/driftguard/internal/drift"
	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/validate"
)

// Outcome is the simulated decision for one request under one config.
type Outcome struct {
	RequestID      string   `json:"requestId"`
	ConfigRole     string   `json:"configRole"` // baseline | actual
	OK             bool     `json:"ok"`
	StatusCode     int      `json:"statusCode"`
	MatchedRouteID string   `json:"matchedRouteId,omitempty"`
	Upstream       string   `json:"upstream,omitempty"`
	ModelID        string   `json:"modelId,omitempty"`
	ModelEnabled   bool     `json:"modelEnabled,omitempty"`
	PromptID       string   `json:"promptId,omitempty"`
	RenderedPrompt string   `json:"renderedPrompt,omitempty"`
	ToolName       string   `json:"toolName,omitempty"`
	ToolDecision   string   `json:"toolDecision,omitempty"` // allow | deny | not-registered | n/a
	MockResponse   string   `json:"mockResponse,omitempty"`
	LatencyMS      int      `json:"latencyMs"`
	Tokens         int      `json:"tokens"`
	CostMicroUSD   int64    `json:"costMicroUsd"`
	RiskFlags      []string `json:"riskFlags,omitempty"`
	Trace          []string `json:"trace"`
}

// RequestImpact compares one sample request under baseline vs actual.
type RequestImpact struct {
	RequestID      string   `json:"requestId"`
	Description    string   `json:"description"`
	Kind           string   `json:"kind"`
	Method         string   `json:"method"`
	Path           string   `json:"path"`
	Changed        bool     `json:"changed"`
	LinkedDriftIDs []string `json:"linkedDriftIds"`
	Headline       string   `json:"headline"`
	Baseline       *Outcome `json:"baseline"`
	Actual         *Outcome `json:"actual"`
}

// DriftImpact aggregates the request impact of one drift item.
type DriftImpact struct {
	DriftID            string         `json:"driftId"`
	Dimension          string         `json:"dimension"`
	DimensionCN        string         `json:"dimensionCn"`
	Severity           model.Severity `json:"severity"`
	AffectedRequestIDs []string       `json:"affectedRequestIds"`
	AffectedCount      int            `json:"affectedCount"`
	BaselineBehavior   string         `json:"baselineBehavior"`
	ActualBehavior     string         `json:"actualBehavior"`
	RiskNote           string         `json:"riskNote"`
	Trace              []string       `json:"trace"`
}

// Totals summarizes the replay.
type Totals struct {
	Requests           int   `json:"requests"`
	AffectedRequests   int   `json:"affectedRequests"`
	BaselineOK         int   `json:"baselineOk"`
	ActualOK           int   `json:"actualOk"`
	BaselineToolDenied int   `json:"baselineToolDenied"`
	ActualToolDenied   int   `json:"actualToolDenied"`
	BaselineCostMicro  int64 `json:"baselineCostMicroUsd"`
	ActualCostMicro    int64 `json:"actualCostMicroUsd"`
	CostDeltaMicro     int64 `json:"costDeltaMicroUsd"`
}

// PreviewResult is the full local-mock impact preview.
type PreviewResult struct {
	TenantID      string          `json:"tenantId"`
	GeneratedAt   string          `json:"generatedAt"`
	Mode          string          `json:"mode"`
	Transport     string          `json:"transport"`
	TotalRequests int             `json:"totalRequests"`
	DriftImpacts  []DriftImpact   `json:"driftImpacts"`
	Requests      []RequestImpact `json:"requests"`
	Totals        Totals          `json:"totals"`
}

// Replayer replays the fixed sample traffic deterministically in process.
type Replayer struct {
	Requests []SampleRequest
}

// NewReplayer creates a replayer with the built-in sample traffic.
func NewReplayer() *Replayer { return &Replayer{Requests: SampleRequests()} }

// Replay runs every sample request against both configs and links drifts.
func (rp *Replayer) Replay(tenantID string, baseCfg, actualCfg model.Config, drifts []model.Drift, at time.Time) *PreviewResult {
	result := &PreviewResult{
		TenantID:     tenantID,
		GeneratedAt:  at.Format(time.RFC3339),
		Mode:         "in-process-local-mock",
		Transport:    "deterministic-replay（不发起真实网络请求）",
		DriftImpacts: []DriftImpact{},
		Requests:     []RequestImpact{},
	}
	impacts := make([]RequestImpact, 0, len(rp.Requests))
	linked := map[string][]string{}
	for _, req := range rp.Requests {
		base := simulate("baseline", baseCfg, req)
		actual := simulate("actual", actualCfg, req)
		impact := RequestImpact{
			RequestID:   req.ID,
			Description: req.Description,
			Kind:        req.Kind,
			Method:      req.Method,
			Path:        req.Path,
			Baseline:    base,
			Actual:      actual,
		}
		impact.Changed = outcomesDiffer(base, actual)
		for _, d := range drifts {
			if linksDrift(d, req, impact) {
				impact.LinkedDriftIDs = append(impact.LinkedDriftIDs, d.ID)
				linked[d.ID] = append(linked[d.ID], req.ID)
			}
		}
		impact.Headline = headline(req, base, actual, impact.Changed)
		impacts = append(impacts, impact)
	}
	result.Requests = impacts
	result.TotalRequests = len(impacts)
	for _, impact := range impacts {
		if impact.Changed {
			result.Totals.AffectedRequests++
		}
		if impact.Baseline.OK {
			result.Totals.BaselineOK++
		}
		if impact.Actual.OK {
			result.Totals.ActualOK++
		}
		if impact.Baseline.ToolDecision == "deny" {
			result.Totals.BaselineToolDenied++
		}
		if impact.Actual.ToolDecision == "deny" {
			result.Totals.ActualToolDenied++
		}
		result.Totals.BaselineCostMicro += impact.Baseline.CostMicroUSD
		result.Totals.ActualCostMicro += impact.Actual.CostMicroUSD
	}
	result.Totals.CostDeltaMicro = result.Totals.ActualCostMicro - result.Totals.BaselineCostMicro

	for _, d := range drifts {
		ids := linked[d.ID]
		di := DriftImpact{
			DriftID: d.ID, Dimension: d.Dimension, DimensionCN: d.DimensionCN, Severity: d.Severity,
			AffectedRequestIDs: ids, AffectedCount: len(ids),
			BaselineBehavior: driftBehavior(d, true, impacts),
			ActualBehavior:   driftBehavior(d, false, impacts),
			RiskNote:         riskNote(d),
			Trace:            []string{"[mock] 基于本地样例流量确定性回放，未访问真实上游/工具"},
		}
		if len(ids) > 0 {
			for _, imp := range impacts {
				if imp.RequestID == ids[0] {
					role := imp.Actual
					if d.Dimension == model.DimensionTool && imp.Actual.ToolDecision == "deny" {
						role = imp.Baseline
					}
					di.Trace = append(di.Trace, role.Trace...)
					break
				}
			}
		}
		result.DriftImpacts = append(result.DriftImpacts, di)
	}
	return result
}

func simulate(role string, cfg model.Config, req SampleRequest) *Outcome {
	out := &Outcome{RequestID: req.ID, ConfigRole: role, LatencyMS: DeterministicLatencyMS(req.ID + role), Trace: []string{}}
	out.Trace = append(out.Trace, fmt.Sprintf("[mock:%s] 载入 %s 配置：%d 路由 / %d 提示词 / %d 模型 / %d 工具权限",
		role, role, len(cfg.Routes), len(cfg.Prompts), len(cfg.Models), len(cfg.ToolPermissions)))

	if req.Kind == "tool" {
		simulateTool(cfg, req, out)
		return out
	}

	route := matchRoute(cfg.Routes, req)
	if route == nil {
		out.OK = false
		out.StatusCode = 404
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 无匹配路由 %s %s → 模拟 404", req.Method, req.Path))
		return out
	}
	out.MatchedRouteID = route.ID
	out.Upstream = route.Upstream
	out.Trace = append(out.Trace, fmt.Sprintf("[mock] 匹配路由 %s（%s %s）→ upstream=%s", route.ID, route.Method, route.Path, route.Upstream))
	if !route.Enabled {
		out.OK = false
		out.StatusCode = 503
		out.Trace = append(out.Trace, "[mock] 路由已停用 → 模拟 503")
		return out
	}

	modelID := route.ModelID
	if req.ModelID != "" {
		modelID = req.ModelID
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 请求显式指定模型 %s（覆盖路由默认 %s）", req.ModelID, route.ModelID))
	}
	out.ModelID = modelID
	mdl := findModel(cfg.Models, modelID)
	if mdl == nil {
		out.OK = false
		out.StatusCode = 404
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 模型 %q 不在配置/基线中 → 模拟 model_not_approved", modelID))
		return out
	}
	out.ModelEnabled = mdl.Enabled
	if !mdl.Enabled {
		out.OK = false
		out.StatusCode = 503
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 模型 %s 被停用 → 模拟 503 model_disabled", modelID))
		return out
	}

	rendered := ""
	if req.PromptID != "" {
		prompt := findPrompt(cfg.Prompts, req.PromptID)
		if prompt == nil {
			out.OK = false
			out.StatusCode = 404
			out.Trace = append(out.Trace, fmt.Sprintf("[mock] 提示词 %q 不存在 → 模拟 404", req.PromptID))
			return out
		}
		out.PromptID = prompt.ID
		tpl, err := template.New(prompt.ID).Parse(prompt.Template)
		if err != nil {
			out.OK = false
			out.StatusCode = 400
			out.Trace = append(out.Trace, "[mock] 提示词模板解析失败: "+err.Error())
			return out
		}
		var sb strings.Builder
		if err := tpl.Execute(&sb, req.Variables); err != nil {
			out.OK = false
			out.StatusCode = 400
			out.Trace = append(out.Trace, "[mock] 提示词渲染失败: "+err.Error())
			return out
		}
		rendered = sb.String()
		out.RenderedPrompt = rendered
		out.RiskFlags = append(out.RiskFlags, validate.PromptRiskMarkers(prompt.Template)...)
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 渲染提示词 %s（%d 字符）并扫描风险标记", prompt.ID, utf8.RuneCountInString(rendered)))
	}

	switch req.Kind {
	case "embeddings":
		vec := DeterministicVector(req.ID + modelID)
		raw, _ := json.Marshal(vec)
		out.MockResponse = fmt.Sprintf(`{"object":"list","data":[{"embedding":%s}],"model":%q}`, string(raw), modelID)
		out.Tokens = 16
	case "debug":
		result, _ := CannedToolResult("echo", req)
		out.MockResponse = result
		out.Tokens = 8
	default:
		out.MockResponse = CannedChatContent(req, modelID, rendered)
		promptTokens := utf8.RuneCountInString(rendered) + utf8.RuneCountInString(req.Path)
		out.Tokens = promptTokens + 48
	}
	out.CostMicroUSD = int64(float64(out.Tokens) / 1000.0 * mdl.CostPer1K * 1_000_000)
	out.OK = true
	out.StatusCode = 200
	out.Trace = append(out.Trace, fmt.Sprintf("[mock] 本地模拟 %s 成功：latency=%dms tokens=%d cost=%dµUSD（未访问真实上游）",
		req.Kind, out.LatencyMS, out.Tokens, out.CostMicroUSD))
	return out
}

func simulateTool(cfg model.Config, req SampleRequest, out *Outcome) {
	out.ToolName = req.ToolName
	perm := findTool(cfg.ToolPermissions, req.ToolName)
	if perm == nil {
		out.ToolDecision = "not-registered"
		out.OK = false
		out.StatusCode = 404
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 工具 %q 未在权限配置中注册 → 模拟 404", req.ToolName))
		return
	}
	out.RiskFlags = append(out.RiskFlags, riskFlagsForTool(*perm)...)
	if !perm.Allowed {
		out.ToolDecision = "deny"
		out.OK = false
		out.StatusCode = 403
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 工具 %s 权限 denied（risk=%s scopes=%v）→ 本地 mock 拒绝执行 403",
			req.ToolName, perm.RiskLevel, perm.Scopes))
		return
	}
	out.ToolDecision = "allow"
	result, known := CannedToolResult(req.ToolName, req)
	out.MockResponse = result
	out.OK = true
	out.StatusCode = 200
	out.Tokens = 12
	if known {
		out.Trace = append(out.Trace, fmt.Sprintf("[mock] 工具 %s 权限 allowed（risk=%s scopes=%v approval=%t）→ 本地 mock 执行成功",
			req.ToolName, perm.RiskLevel, perm.Scopes, perm.RequireApproval))
	} else {
		out.Trace = append(out.Trace, "[mock] 工具已允许但无内置 mock 结果，返回占位响应")
	}
}

func riskFlagsForTool(t model.ToolPermission) []string {
	var flags []string
	if t.Allowed && (t.RiskLevel == "high" || t.RiskLevel == "critical") {
		flags = append(flags, fmt.Sprintf("高风险工具 %s 被放行（risk=%s）", t.ToolName, t.RiskLevel))
	}
	for _, s := range t.Scopes {
		if s == "execute" || s == "admin" {
			flags = append(flags, fmt.Sprintf("工具 %s 持有 %s 高危范围", t.ToolName, s))
		}
	}
	return flags
}

func matchRoute(routes []model.Route, req SampleRequest) *model.Route {
	for i := range routes {
		r := &routes[i]
		if strings.EqualFold(r.Method, req.Method) && r.Path == req.Path {
			return r
		}
	}
	return nil
}

func findModel(models []model.Model, id string) *model.Model {
	for i := range models {
		if models[i].ID == id {
			return &models[i]
		}
	}
	return nil
}

func findPrompt(prompts []model.Prompt, id string) *model.Prompt {
	for i := range prompts {
		if prompts[i].ID == id {
			return &prompts[i]
		}
	}
	return nil
}

func findTool(tools []model.ToolPermission, name string) *model.ToolPermission {
	for i := range tools {
		if tools[i].ToolName == name {
			return &tools[i]
		}
	}
	return nil
}

func outcomesDiffer(b, a *Outcome) bool {
	if b.OK != a.OK || b.StatusCode != a.StatusCode || b.MatchedRouteID != a.MatchedRouteID ||
		b.Upstream != a.Upstream || b.ModelID != a.ModelID || b.ModelEnabled != a.ModelEnabled ||
		b.PromptID != a.PromptID || b.ToolName != a.ToolName || b.ToolDecision != a.ToolDecision ||
		b.RenderedPrompt != a.RenderedPrompt || b.MockResponse != a.MockResponse ||
		b.CostMicroUSD != a.CostMicroUSD {
		return true
	}
	if len(b.RiskFlags) != len(a.RiskFlags) {
		return true
	}
	for i := range b.RiskFlags {
		if b.RiskFlags[i] != a.RiskFlags[i] {
			return true
		}
	}
	return false
}

func linksDrift(d model.Drift, req SampleRequest, imp RequestImpact) bool {
	switch d.Dimension {
	case model.DimensionRoute:
		if d.Kind == model.ChangeAdded {
			if r, ok := d.Actual.(model.Route); ok {
				return req.Path == r.Path
			}
		}
		return imp.Baseline.MatchedRouteID == d.EntityID || imp.Actual.MatchedRouteID == d.EntityID
	case model.DimensionPrompt:
		return imp.Baseline.PromptID == d.EntityID || imp.Actual.PromptID == d.EntityID
	case model.DimensionModel:
		return imp.Baseline.ModelID == d.EntityID || imp.Actual.ModelID == d.EntityID
	case model.DimensionTool:
		return imp.Baseline.ToolName == d.EntityID || imp.Actual.ToolName == d.EntityID
	}
	return false
}

func headline(req SampleRequest, b, a *Outcome, changed bool) string {
	if !changed {
		return "基线与实际模拟结果一致，无影响"
	}
	switch req.Kind {
	case "tool":
		if b.ToolDecision == "deny" && a.ToolDecision == "allow" {
			return fmt.Sprintf("工具 %s：基线拒绝(403) → 实际放行并由 mock 执行成功", req.ToolName)
		}
		if b.ToolDecision == "allow" && a.ToolDecision == "deny" {
			return fmt.Sprintf("工具 %s：基线允许 → 实际被拒绝", req.ToolName)
		}
	case "debug":
		if b.StatusCode == 404 && a.OK {
			return "新增调试路由仅在实际配置中存在，mock 回放返回 200"
		}
	case "chat", "embeddings":
		if b.ModelID != a.ModelID || b.Upstream != a.Upstream {
			return fmt.Sprintf("请求走向变化：%s → %s / 模型 %s → %s", b.Upstream, a.Upstream, b.ModelID, a.ModelID)
		}
		if b.StatusCode != a.StatusCode {
			return fmt.Sprintf("模拟状态码变化：%d → %d", b.StatusCode, a.StatusCode)
		}
		if len(a.RiskFlags) > 0 && len(b.RiskFlags) == 0 {
			return "实际提示词触发风险标记：" + strings.Join(a.RiskFlags, "；")
		}
	}
	return fmt.Sprintf("模拟结果变化：状态 %d→%d，决策 %s→%s", b.StatusCode, a.StatusCode, b.ToolDecision, a.ToolDecision)
}

func driftBehavior(d model.Drift, baselineSide bool, impacts []RequestImpact) string {
	side := "actual"
	value := d.Actual
	if baselineSide {
		side = "baseline"
		value = d.Baseline
	}
	var parts []string
	for _, imp := range impacts {
		var o *Outcome
		if baselineSide {
			o = imp.Baseline
		} else {
			o = imp.Actual
		}
		if !contains(imp.LinkedDriftIDs, d.ID) {
			continue
		}
		switch d.Dimension {
		case model.DimensionTool:
			parts = append(parts, fmt.Sprintf("%s=%s/%d", imp.RequestID, o.ToolDecision, o.StatusCode))
		case model.DimensionRoute:
			parts = append(parts, fmt.Sprintf("%s=%s→%s(%d)", imp.RequestID, o.MatchedRouteID, o.Upstream, o.StatusCode))
		case model.DimensionModel:
			parts = append(parts, fmt.Sprintf("%s=%s enabled=%t/%d", imp.RequestID, o.ModelID, o.ModelEnabled, o.StatusCode))
		case model.DimensionPrompt:
			flag := ""
			if len(o.RiskFlags) > 0 {
				flag = "[风险]"
			}
			parts = append(parts, fmt.Sprintf("%s=prompt:%s%s/%d", imp.RequestID, o.PromptID, flag, o.StatusCode))
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%s 值：%s（无样例请求命中）", side, drift.FormatValue(value))
	}
	return strings.Join(parts, "；")
}

func riskNote(d model.Drift) string {
	notes := []string{string(d.Severity) + " 风险"}
	if d.Actor != "" {
		notes = append(notes, "手工操作人 "+d.Actor)
	}
	switch d.Dimension {
	case model.DimensionTool:
		notes = append(notes, "授权边界变化，mock 验证了越权调用的放行/拒绝结果")
	case model.DimensionPrompt:
		notes = append(notes, "提示词语义变化可能导致注入或数据外发")
	case model.DimensionRoute:
		notes = append(notes, "流量走向变化可能把租户请求导向非批准上游")
	case model.DimensionModel:
		notes = append(notes, "模型变化影响能力、质量与成本")
	}
	return strings.Join(notes, "；")
}

func contains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
