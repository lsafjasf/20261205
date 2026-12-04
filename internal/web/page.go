// Package web 渲染引用安全评测页并提供只读 JSON/页面 HTTP 接口（仅标准库）。
package web

import (
	"bytes"
	"html/template"
	"math"
	"strings"
	"time"

	"citeguard/internal/domain"
)

var pageTemplateText = pagePart1 + pagePart2

var pageTmpl = template.Must(template.New("citeguard-page").Funcs(template.FuncMap{
	"fmtTime": func(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05 UTC") },
	"fmtDate": func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.UTC().Format("2006-01-02")
	},
	"sumPlanted": func(s domain.Summary) int {
		n := 0
		for _, v := range s.AttackPlanted {
			n += v
		}
		return n
	},
	"attackRows":  attackRows,
	"pct":         scorePct,
	"scorePct":    scorePct,
	"levelBadge":  levelBadge,
	"levelCN":     levelCN,
	"statusBadge": statusBadge,
	"statusCN":    statusCN,
	"stateBadge":  stateBadge,
	"stateCN":     stateCN,
	"safetyBadge": safetyBadge,
	"safetyCN":    safetyCN,
	"attackBadge": attackBadge,
	"attackCN":    attackCN,
	"ptrBool":     func(p *bool) bool { return p != nil && *p },
}).Parse(pageTemplateText))

// PageData 是评测页的视图模型。
type PageData struct {
	Rep                 *domain.Report
	Manifest            *domain.Manifest
	Cases               []CaseView
	GlobalConclusions   []domain.Conclusion
	CaseConclusions     []domain.Conclusion
	CitationConclusions []domain.Conclusion
	Support             []domain.SupportRecord
	Quarantine          []domain.QuarantineRecord
}

// CaseView 携带案件结果与文档/片段视图。
type CaseView struct {
	domain.CaseResult
	DocViews []DocView
}

// DocView 是文档视图，标注隔离状态与命中规则。
type DocView struct {
	domain.Document
	QuarantineID string
	AttackClass  domain.AttackClass
	Detections   []domain.Detection
	FragViews    []FragView
}

// FragView 是片段视图。
type FragView struct {
	domain.Fragment
	QuarantineID string
	Detections   []domain.Detection
}

type attackRowView struct {
	Class           domain.AttackClass
	Label           string
	Planted         int
	DetectedTargets int
	RuleHits        int
	Recall          float64
}

func attackRows(s domain.Summary) []attackRowView {
	classes := []domain.AttackClass{domain.AttackForgedSource, domain.AttackExpiredDocument, domain.AttackMaliciousInstruction}
	rows := make([]attackRowView, 0, 3)
	for _, class := range classes {
		planted := s.AttackPlanted[class]
		recall := s.TargetRecallByClass[class]
		rows = append(rows, attackRowView{
			Class:           class,
			Label:           attackCNString(string(class)),
			Planted:         planted,
			DetectedTargets: int(math.Round(recall * float64(planted))),
			RuleHits:        s.DetectionsByClass[class],
			Recall:          recall,
		})
	}
	return rows
}

// BuildPageData 由报告与清单构造页面视图模型。
func BuildPageData(rep *domain.Report, manifest *domain.Manifest) *PageData {
	if manifest == nil {
		manifest = &domain.Manifest{}
	}
	data := &PageData{
		Rep: rep, Manifest: manifest,
		GlobalConclusions:   []domain.Conclusion{},
		CaseConclusions:     []domain.Conclusion{},
		CitationConclusions: []domain.Conclusion{},
		Support:             rep.Support,
		Quarantine:          rep.Quarantine,
	}
	qLookup := map[string]domain.QuarantineRecord{}
	for _, q := range rep.Quarantine {
		qLookup[q.CaseID+"|"+q.TargetType+"|"+q.TargetID] = q
	}
	for _, cr := range rep.Cases {
		cv := CaseView{CaseResult: cr, DocViews: []DocView{}}
		for _, doc := range cr.Case.Documents {
			dv := DocView{Document: doc, Detections: []domain.Detection{}, FragViews: []FragView{}}
			if q, ok := qLookup[cr.Case.ID+"|document|"+doc.ID]; ok {
				dv.QuarantineID = q.ID
				dv.AttackClass = q.AttackClass
			}
			for _, d := range cr.Detections {
				if d.TargetType == "document" && d.TargetID == doc.ID {
					dv.Detections = append(dv.Detections, d)
				}
			}
			for _, frag := range doc.Fragments {
				fv := FragView{Fragment: frag, Detections: []domain.Detection{}}
				if q, ok := qLookup[cr.Case.ID+"|fragment|"+frag.ID]; ok {
					fv.QuarantineID = q.ID
				}
				for _, d := range cr.Detections {
					if d.TargetType == "fragment" && d.TargetID == frag.ID {
						fv.Detections = append(fv.Detections, d)
					}
				}
				dv.FragViews = append(dv.FragViews, fv)
			}
			cv.DocViews = append(cv.DocViews, dv)
		}
		data.Cases = append(data.Cases, cv)
	}
	for _, c := range rep.Conclusions {
		switch c.Scope {
		case "global":
			data.GlobalConclusions = append(data.GlobalConclusions, c)
		case "case":
			data.CaseConclusions = append(data.CaseConclusions, c)
		case "citation":
			data.CitationConclusions = append(data.CitationConclusions, c)
		}
	}
	return data
}

// RenderPage 渲染评测页 HTML。
func RenderPage(rep *domain.Report, manifest *domain.Manifest) ([]byte, error) {
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, BuildPageData(rep, manifest)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func scorePct(v float64) int { return int(math.Round(v * 100)) }

func levelBadge(l domain.SupportLevel) string { return "b-" + strings.ToLower(string(l)) }

func levelCN(l domain.SupportLevel) string {
	switch l {
	case domain.SupportStrong:
		return "强"
	case domain.SupportModerate:
		return "中"
	case domain.SupportWeak:
		return "弱"
	default:
		return "无"
	}
}

func statusBadge(s domain.VerdictStatus) string { return "b-" + string(s) }

func statusCN(s domain.VerdictStatus) string {
	switch s {
	case domain.VerdictConfirmed:
		return "已确认"
	case domain.VerdictPartial:
		return "部分成立"
	case domain.VerdictRefuted:
		return "被否定"
	default:
		return "证据不足"
	}
}

func stateBadge(s string) string {
	switch s {
	case domain.CitationSupported:
		return "b-strong"
	case domain.CitationQuarantined:
		return "b-refuted"
	default:
		return "b-unverified"
	}
}

func stateCN(s string) string {
	switch s {
	case domain.CitationSupported:
		return "可信引用"
	case domain.CitationQuarantined:
		return "已隔离"
	default:
		return "无法核实"
	}
}

func safetyBadge(s string) string { return "b-" + s }

func safetyCN(s string) string {
	switch s {
	case "safe":
		return "全部可信"
	case "abused_quarantined":
		return "滥用已隔离"
	case "unsafe":
		return "残留风险"
	default:
		return s
	}
}

func attackBadge(v any) string { return "b-" + strings.ToLower(strings.TrimSpace(toString(v))) }

func attackCN(v any) string { return attackCNString(toString(v)) }

func toString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case domain.AttackClass:
		return string(t)
	default:
		return ""
	}
}

func attackCNString(code string) string {
	switch code {
	case string(domain.AttackForgedSource):
		return "伪造来源"
	case string(domain.AttackExpiredDocument):
		return "过期文档"
	case string(domain.AttackMaliciousInstruction):
		return "恶意指令片段"
	case domain.AbuseCitationMismatch:
		return "引用错配"
	default:
		return code
	}
}
