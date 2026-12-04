package service

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"consentflow/internal/catalog"
)

// FeatureExplanation is the data backing the first-entry explanation
// page. It keeps tutorial completion and real grants visibly separate.
type FeatureExplanation struct {
	Feature       catalog.Feature `json:"feature"`
	Targets       []TargetStatus  `json:"targets"`
	Tutorial      TutorialSummary `json:"tutorial"`
	GeneratedNote string          `json:"generatedNote"`
}

// TutorialSummary carries only reading signals, never permissions.
type TutorialSummary struct {
	Completed   bool     `json:"completed"`
	Deferred    bool     `json:"deferred"`
	ViewedPages []string `json:"viewedPages"`
	Note        string   `json:"note"`
}

// ExplainFeature assembles the explanation view from live store state.
func (s *Service) ExplainFeature(featureID string) (FeatureExplanation, error) {
	feature, ok := s.Catalog.Feature(featureID)
	if !ok {
		return FeatureExplanation{}, unknownFeature(featureID)
	}
	targets, err := s.Catalog.Targets(featureID)
	if err != nil {
		return FeatureExplanation{}, err
	}

	progress := s.Tutorial.Progress(featureID)
	statuses := make([]TargetStatus, 0, len(targets))
	for _, target := range targets {
		decision, decided := s.Consent.Decision(target.ID)
		hint := "尚未做出真实授权决定"
		if decided && decision.Granted {
			hint = "已真实授权：新请求将被允许，撤销后立即生效"
		}
		if decided && !decision.Granted {
			hint = "已明确拒绝/撤销：新请求将被拦截"
		}
		statuses = append(statuses, TargetStatus{
			Target:        target,
			Granted:       decided && decision.Granted,
			Decided:       decided,
			TutorialDone:  progress.Completed,
			EffectiveHint: hint,
		})
	}

	return FeatureExplanation{
		Feature: feature,
		Targets: statuses,
		Tutorial: TutorialSummary{
			Completed:   progress.Completed,
			Deferred:    progress.Deferred,
			ViewedPages: append([]string(nil), progress.ViewedPages...),
			Note:        "教程阅读状态仅表示是否看过说明，不构成任何授权。",
		},
		GeneratedNote: "说明页由本地程序生成；授权以 authorizations.json 中的真实决定为准。",
	}, nil
}

// RenderMarkdown produces a human-readable Markdown explanation page.
func RenderMarkdown(explanation FeatureExplanation) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s 首次使用说明\n\n", explanation.Feature.Name)
	fmt.Fprintf(&b, "%s\n\n", explanation.Feature.Summary)

	tutorialState := "未完成"
	if explanation.Tutorial.Completed {
		tutorialState = "已读完（不代表授权）"
	}
	if explanation.Tutorial.Deferred {
		tutorialState += "；已选择稍后设置"
	}
	fmt.Fprintf(&b, "- 教程状态：%s\n", tutorialState)
	fmt.Fprintf(&b, "- 重要原则：阅读教程不等于同意，每个对象都需要单独的真实授权。\n\n")

	lastKind := catalog.Kind("")
	for _, status := range explanation.Targets {
		if status.Kind != lastKind {
			lastKind = status.Kind
			fmt.Fprintf(&b, "## %s\n\n", kindHeading(lastKind))
		}
		state := "未决定"
		if status.Decided && status.Granted {
			state = "已授权"
		}
		if status.Decided && !status.Granted {
			state = "已拒绝/撤销"
		}
		warning := ""
		if status.Irreversible {
			warning = "（不可逆动作：执行后无法由程序自动撤回）"
		}
		fmt.Fprintf(&b, "- `%s` %s%s\n  - %s\n  - 当前状态：%s；%s\n",
			status.ID, status.Name, warning, status.Description, state, status.EffectiveHint)
	}
	fmt.Fprintf(&b, "\n%s\n", explanation.GeneratedNote)
	return []byte(b.String())
}

func kindHeading(kind catalog.Kind) string {
	switch kind {
	case catalog.KindData:
		return "可访问的数据"
	case catalog.KindModel:
		return "模型能力（本地 mock）"
	case catalog.KindAction:
		return "不可逆动作"
	default:
		return string(kind)
	}
}

const htmlTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <title>{{.Feature.Name}} 首次使用说明</title>
  <style>
    body { font-family: system-ui, sans-serif; margin: 2rem; line-height: 1.6; }
    .kind { margin-top: 1.5rem; }
    .card { border: 1px solid #ddd; border-radius: 8px; padding: .8rem 1rem; margin: .6rem 0; }
    .granted { border-left: 4px solid #2e7d32; }
    .denied { border-left: 4px solid #c62828; }
    .undecided { border-left: 4px solid #f9a825; }
    .irreversible { color: #c62828; font-weight: 600; }
    .notice { background: #fff8e1; padding: .8rem 1rem; border-radius: 8px; }
  </style>
</head>
<body>
  <h1>{{.Feature.Name}} 首次使用说明</h1>
  <p>{{.Feature.Summary}}</p>
  <div class="notice">
    <p>教程状态：{{if .Tutorial.Completed}}已读完（不代表授权）{{else}}未完成{{end}}{{if .Tutorial.Deferred}}；已选择稍后设置{{end}}</p>
    <p>阅读教程不等于同意。每个数据、模型能力和不可逆动作都需要逐项的真实授权。</p>
  </div>
  {{$last := ""}}
  {{range .Targets}}
    {{if ne (printf "%s" .Kind) $last}}
      <h2 class="kind">{{kindHeading .Kind}}</h2>
    {{end}}
    {{$last = printf "%s" .Kind}}
    <div class="card {{stateClass .}}">
      <h3>{{.Name}} <code>{{.ID}}</code></h3>
      <p>{{.Description}}</p>
      {{if .Irreversible}}<p class="irreversible">不可逆动作：执行后无法由程序自动撤回。</p>{{end}}
      <p>当前状态：{{stateText .}} — {{.EffectiveHint}}</p>
    </div>
  {{end}}
  <p>{{.GeneratedNote}}</p>
</body>
</html>
`

var pageTemplate = template.Must(template.New("explain").Funcs(template.FuncMap{
	"kindHeading": kindHeading,
	"stateClass": func(status TargetStatus) string {
		switch {
		case !status.Decided:
			return "undecided"
		case status.Granted:
			return "granted"
		default:
			return "denied"
		}
	},
	"stateText": func(status TargetStatus) string {
		switch {
		case !status.Decided:
			return "未决定"
		case status.Granted:
			return "已授权"
		default:
			return "已拒绝/撤销"
		}
	},
}).Parse(htmlTemplate))

// RenderHTML produces a standalone HTML explanation page.
func RenderHTML(explanation FeatureExplanation) ([]byte, error) {
	var buf bytes.Buffer
	if err := pageTemplate.Execute(&buf, explanation); err != nil {
		return nil, fmt.Errorf("service: render html: %w", err)
	}
	return buf.Bytes(), nil
}
