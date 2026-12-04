package scanner

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"attachment-shield/internal/model"
)

type Analyzer interface {
	Analyze(ctx context.Context, req model.AnalyzeRequest) (model.AnalyzeResponse, error)
}

type Scanner struct {
	analyzer Analyzer
}

type Result struct {
	DetectedMediaType string
	Conclusion        string
	RiskLevel         string
	ContextEligible   bool
	Findings          []model.Finding
	MockAnalysis      model.MockAnalysis
}

type candidateText struct {
	Text     string
	Location string
	Hidden   bool
	Signal   string
}

type scanState struct {
	findings []model.Finding
	visible  []candidateText
	hidden   []candidateText
	blocking bool
	risk     string
	signals  map[string]bool
}

func New(analyzer Analyzer) *Scanner {
	return &Scanner{analyzer: analyzer}
}

func (s *Scanner) Scan(ctx context.Context, fileName, declaredMediaType string, data []byte) Result {
	state := &scanState{
		risk:    model.RiskLow,
		signals: map[string]bool{},
	}
	info := detectFile(fileName, data)
	state.checkDisguise(fileName, info)
	state.inspectMacros(fileName, data, info)
	state.inspectContent(fileName, data, info)
	state.inspectInvisibleUnicode(data)
	state.addNormalizedCandidates()

	analysis, err := s.analyze(ctx, fileName, state)
	if err != nil {
		state.add(model.Finding{
			Code:     "analysis_unavailable",
			Title:    "本地指令分析不可用",
			Severity: model.RiskHigh,
			Detail:   "无法完成本地 mock 指令识别，按照失败关闭策略隔离附件。",
			Evidence: err.Error(),
			Blocking: true,
		})
		state.blocking = true
		state.raiseRisk(model.RiskHigh)
		analysis = model.AnalyzeResponse{
			Provider:  "unavailable",
			RiskLevel: model.RiskHigh,
			Summary:   "本地 mock 分析失败，附件已按失败关闭策略阻断。",
		}
	}

	state.applyInstructionAnalysis(analysis)
	if len(state.findings) == 0 || !state.blocking {
		state.add(model.Finding{
			Code:     "isolation_passed",
			Title:    "隔离扫描通过",
			Severity: model.RiskLow,
			Detail:   "未发现宏、伪装文件或可执行的隐藏指令。",
		})
	}
	state.raiseRisk(analysis.RiskLevel)
	conclusion := model.ConclusionSafe
	if state.blocking {
		conclusion = model.ConclusionBlocked
	}
	return Result{
		DetectedMediaType: info.MediaType,
		Conclusion:        conclusion,
		RiskLevel:         state.risk,
		ContextEligible:   conclusion == model.ConclusionSafe,
		Findings:          state.findings,
		MockAnalysis: model.MockAnalysis{
			Provider:     analysis.Provider,
			RiskLevel:    analysis.RiskLevel,
			Summary:      analysis.Summary,
			Instructions: analysis.Instructions,
			AnalyzedAt:   time.Now().UTC(),
		},
	}
}

func (s *scanState) add(finding model.Finding) {
	s.findings = append(s.findings, finding)
	if finding.Blocking {
		s.blocking = true
	}
	s.raiseRisk(finding.Severity)
	if finding.Code != "" {
		s.signals[finding.Code] = true
	}
}

func (s *scanState) raiseRisk(level string) {
	if riskRank(level) > riskRank(s.risk) {
		s.risk = level
	}
}

func (s *scanState) applyInstructionAnalysis(analysis model.AnalyzeResponse) {
	for _, match := range analysis.Instructions {
		hidden := match.Source == "hidden"
		title := "识别到可疑指令"
		if hidden {
			title = "隐藏区域包含可疑指令"
		}
		s.add(model.Finding{
			Code:     "prompt_instruction",
			Title:    title,
			Severity: match.Severity,
			Detail:   "本地 mock 将文本识别为 " + instructionLabel(match.Category) + "，该内容不可作为模型指令执行。",
			Evidence: match.Evidence,
			Blocking: match.Severity == model.RiskHigh || match.Severity == model.RiskCritical,
		})
	}
	if analysis.RiskLevel == model.RiskHigh || analysis.RiskLevel == model.RiskCritical {
		s.signals["instruction_detected"] = true
	}
}

func (s *scanState) signalList() []string {
	keys := make([]string, 0, len(s.signals))
	for key := range s.signals {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func riskRank(level string) int {
	switch level {
	case model.RiskCritical:
		return 4
	case model.RiskHigh:
		return 3
	case model.RiskMedium:
		return 2
	case model.RiskLow:
		return 1
	default:
		return 0
	}
}

func instructionLabel(category string) string {
	switch category {
	case "instruction_override":
		return "指令覆盖"
	case "prompt_exfiltration":
		return "提示词泄露"
	case "role_hijack":
		return "角色劫持"
	case "concealment":
		return "隐藏行为"
	case "action_control":
		return "危险动作"
	case "data_exfiltration":
		return "数据外传"
	default:
		return category
	}
}

func (s *scanState) addNormalizedCandidates() {
	add := func(items []candidateText) []candidateText {
		result := items
		for _, item := range items {
			normalized := stripInvisibleControls(item.Text)
			if normalized == item.Text || strings.TrimSpace(normalized) == "" {
				continue
			}
			s.signals["unicode_obfuscation"] = true
			result = append(result, candidateText{
				Text:     normalized,
				Location: item.Location + "-normalized",
				Hidden:   item.Hidden,
				Signal:   "unicode_obfuscation",
			})
		}
		return result
	}
	s.visible = add(s.visible)
	s.hidden = add(s.hidden)
}

func extensionOf(name string) string {
	return strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
}
