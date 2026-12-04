package degrade

import "time"

// Level is the severity of the AI service degradation ladder.
// The value increases as service capability is removed.
type Level int

const (
	LevelNormal Level = iota
	LevelToolsOff
	LevelFallbackModel
	LevelContextReduced
	LevelGenerationOff
	LevelReadOnly
)

const (
	CodeNormal         = "normal"
	CodeToolsOff       = "tools-off"
	CodeFallbackModel  = "fallback-model"
	CodeContextReduced = "context-reduced"
	CodeGenerationOff  = "generation-off"
	CodeReadOnly       = "read-only"
	DirectionDegrade   = "degrade"
	DirectionRelease   = "release"
)

// Capabilities describes what remains available at a ladder level.
type Capabilities struct {
	ToolsEnabled      bool `json:"toolsEnabled"`
	PrimaryModel      bool `json:"primaryModel"`
	FallbackModel     bool `json:"fallbackModel"`
	ContextTokens     int  `json:"contextTokens"`
	GenerationEnabled bool `json:"generationEnabled"`
	WritesEnabled     bool `json:"writesEnabled"`
	ReadOnly          bool `json:"readOnly"`
}

// Stage is one rung of the ladder. Trigger and UserImpact are intentionally
// part of the API contract so the status page never invents its own copy.
type Stage struct {
	Level             Level        `json:"level"`
	Code              string       `json:"code"`
	Name              string       `json:"name"`
	ShortName         string       `json:"shortName"`
	Summary           string       `json:"summary"`
	Trigger           string       `json:"trigger"`
	TriggerConditions []string     `json:"triggerConditions"`
	UserImpact        string       `json:"userImpact"`
	UserImpacts       []string     `json:"userImpacts"`
	Capabilities      Capabilities `json:"capabilities"`
}

// Observation is a deterministic metric sample produced by the local mock.
type Observation struct {
	At                  time.Time `json:"at"`
	AvailabilityPct     float64   `json:"availabilityPct"`
	ToolErrorRate       float64   `json:"toolErrorRate"`
	ToolLatencyP95MS    float64   `json:"toolLatencyP95Ms"`
	ModelErrorRate      float64   `json:"modelErrorRate"`
	ContextUsagePct     float64   `json:"contextUsagePct"`
	GenerationErrorRate float64   `json:"generationErrorRate"`
	QueueDepth          int       `json:"queueDepth"`
}

// HealthScore is a compact 0-100 summary used by the status page.
func (o Observation) HealthScore() float64 {
	score := o.AvailabilityPct*0.35 +
		(100-o.ToolErrorRate)*0.12 +
		(100-o.ModelErrorRate)*0.18 +
		(100-o.GenerationErrorRate)*0.20 +
		(100-o.ContextUsagePct)*0.10 +
		minFloat(100, o.ToolLatencyP95MS/40)*0.05
	return round1(score)
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

// Ladder returns the canonical five-rung fault ladder. Level 0 is the
// healthy base state; levels 1-5 are the required degradation stages.
func Ladder() []Stage {
	return []Stage{
		{
			Level: LevelNormal, Code: CodeNormal, Name: "正常运行",
			ShortName: "正常",
			Summary:   "全部能力在线，未触发任何降级条件。",
			Trigger:   "可用性 ≥ 95%，工具、模型与生成错误率均低于降级阈值。",
			TriggerConditions: []string{
				"可用性 ≥ 95%",
				"工具错误率 < 25% 且 P95 延迟 < 1.8s",
				"主模型与生成错误率 < 35%",
			},
			UserImpact: "工具调用、主模型推理、完整上下文和内容生成均可用。",
			UserImpacts: []string{
				"搜索、代码执行与外部写入全部可用",
				"完整历史上下文和流式生成可用",
			},
			Capabilities: Capabilities{ToolsEnabled: true, PrimaryModel: true, FallbackModel: true, ContextTokens: 128000, GenerationEnabled: true, WritesEnabled: true},
		},
		{
			Level: LevelToolsOff, Code: CodeToolsOff, Name: "停止工具",
			ShortName: "停工具",
			Summary:   "禁用外部工具，保留模型基础回答能力。",
			Trigger:   "工具错误率连续 2 个窗口 ≥ 25%，或工具 P95 延迟 ≥ 1.8s。",
			TriggerConditions: []string{
				"工具错误率 ≥ 25%，持续 2 个采样窗口",
				"工具调用 P95 延迟 ≥ 1.8s",
				"搜索、代码执行或外部写入连续超时",
			},
			UserImpact: "搜索、代码执行与外部写入不可用；模型仍可基于已有上下文回答，动作类请求会明确提示不可用。",
			UserImpacts: []string{
				"不能再调用工具、检索实时信息或执行代码",
				"已有上下文内的问答与总结仍可继续",
			},
			Capabilities: Capabilities{ToolsEnabled: false, PrimaryModel: true, FallbackModel: true, ContextTokens: 128000, GenerationEnabled: true, WritesEnabled: false},
		},
		{
			Level: LevelFallbackModel, Code: CodeFallbackModel, Name: "切换模型",
			ShortName: "换模型",
			Summary:   "主模型故障，切换至备用模型承接请求。",
			Trigger:   "主模型错误率连续 2 个窗口 ≥ 35%，或触发限流/窗口耗尽。",
			TriggerConditions: []string{
				"主模型错误率 ≥ 35%，持续 2 个采样窗口",
				"主模型限流或上下文窗口耗尽",
				"主模型 P95 延迟超过 8s",
			},
			UserImpact: "请求切换至备用模型；推理质量、长文一致性和复杂指令遵循能力下降，响应延迟可能增加。",
			UserImpacts: []string{
				"回答质量降级，复杂任务可能需要重试",
				"工具仍保持关闭，写入能力不可用",
			},
			Capabilities: Capabilities{ToolsEnabled: false, PrimaryModel: false, FallbackModel: true, ContextTokens: 128000, GenerationEnabled: true, WritesEnabled: false},
		},
		{
			Level: LevelContextReduced, Code: CodeContextReduced, Name: "降低上下文",
			ShortName: "降上下文",
			Summary:   "压缩上下文窗口，控制推理负载与成本。",
			Trigger:   "上下文占用连续 2 个窗口 ≥ 90%，或输入超过 64k tokens。",
			TriggerConditions: []string{
				"上下文占用 ≥ 90%，持续 2 个采样窗口",
				"单次输入超过 64k tokens",
				"长上下文导致队列深度持续超过 30",
			},
			UserImpact: "历史上下文压缩至最近 16k tokens；早期对话可能丢失，复杂多轮任务需要重新提供背景。",
			UserImpacts: []string{
				"早期对话与附件摘要可能被截断",
				"长文档分析和多轮追问的完整性下降",
			},
			Capabilities: Capabilities{ToolsEnabled: false, PrimaryModel: false, FallbackModel: true, ContextTokens: 16000, GenerationEnabled: true, WritesEnabled: false},
		},
		{
			Level: LevelGenerationOff, Code: CodeGenerationOff, Name: "关闭生成",
			ShortName: "停生成",
			Summary:   "停止新生成，保护已运行任务并保留查看能力。",
			Trigger:   "可用性连续 2 个窗口 < 70%，或生成错误率 ≥ 60%。",
			TriggerConditions: []string{
				"可用性 < 70%，持续 2 个采样窗口",
				"内容生成错误率 ≥ 60%",
				"队列深度超过 50 且持续堆积",
			},
			UserImpact: "暂停新的生成任务；正在运行的任务最多再降一级后暂停，用户仅可查看已有输出。",
			UserImpacts: []string{
				"新任务会被拒绝或进入暂停队列",
				"已完成内容只读可查，流式输出停止",
			},
			Capabilities: Capabilities{ToolsEnabled: false, PrimaryModel: false, FallbackModel: false, ContextTokens: 0, GenerationEnabled: false, WritesEnabled: false},
		},
		{
			Level: LevelReadOnly, Code: CodeReadOnly, Name: "只读结果",
			ShortName: "只读",
			Summary:   "进入只读模式，仅提供已归档结果。",
			Trigger:   "可用性连续 2 个窗口 < 35%，或主模型与生成错误率均 ≥ 80%。",
			TriggerConditions: []string{
				"可用性 < 35%，持续 2 个采样窗口",
				"主模型错误率 ≥ 80% 且生成错误率 ≥ 80%",
				"依赖服务完全不可达或熔断打开",
			},
			UserImpact: "服务进入只读模式；禁止新建任务、生成内容和调用工具，仅返回已归档结果。",
			UserImpacts: []string{
				"所有新建任务与生成请求被拒绝",
				"历史结果、归档内容仍可查看与下载",
			},
			Capabilities: Capabilities{ToolsEnabled: false, PrimaryModel: false, FallbackModel: false, ContextTokens: 0, GenerationEnabled: false, WritesEnabled: false, ReadOnly: true},
		},
	}
}

// StageFor returns the ladder definition for a level.
func StageFor(level Level) Stage {
	ladder := Ladder()
	if int(level) < 0 || int(level) >= len(ladder) {
		return ladder[0]
	}
	return ladder[level]
}

// TargetLevel maps a mock observation to the most severe triggered rung.
// Highest-severity predicates win, while the engine still moves only one
// adjacent rung per transition.
func TargetLevel(o Observation) Level {
	switch {
	case o.AvailabilityPct < 35 ||
		(o.ModelErrorRate >= 80 && o.GenerationErrorRate >= 80):
		return LevelReadOnly
	case o.AvailabilityPct < 70 || o.GenerationErrorRate >= 60:
		return LevelGenerationOff
	case o.ContextUsagePct >= 90 ||
		(o.ModelErrorRate >= 55 && o.ToolErrorRate >= 50):
		return LevelContextReduced
	case o.ModelErrorRate >= 35:
		return LevelFallbackModel
	case o.ToolErrorRate >= 25 || o.ToolLatencyP95MS >= 1800:
		return LevelToolsOff
	default:
		return LevelNormal
	}
}

// TriggerReason explains why a particular rung was selected.
func TriggerReason(o Observation, level Level) string {
	switch level {
	case LevelToolsOff:
		if o.ToolErrorRate >= 25 {
			return "工具错误率越过 25%"
		}
		return "工具 P95 延迟越过 1.8s"
	case LevelFallbackModel:
		return "主模型错误率越过 35%"
	case LevelContextReduced:
		if o.ContextUsagePct >= 90 {
			return "上下文占用越过 90%"
		}
		return "模型与工具错误率同时越过 50%"
	case LevelGenerationOff:
		if o.AvailabilityPct < 70 {
			return "可用性跌破 70%"
		}
		return "生成错误率越过 60%"
	case LevelReadOnly:
		if o.AvailabilityPct < 35 {
			return "可用性跌破 35%"
		}
		return "主模型与生成错误率同时越过 80%"
	default:
		return "健康指标已恢复至正常阈值"
	}
}
