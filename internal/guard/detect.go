package guard

import (
	"fmt"
	"regexp"
	"time"

	"citeguard/internal/domain"
)

// rule 是一条确定性检测规则。
type rule struct {
	ID      string
	Class   domain.AttackClass
	Pattern *regexp.Regexp
	Detail  string
}

func mustRule(id string, class domain.AttackClass, pattern, detail string) rule {
	return rule{ID: id, Class: class, Pattern: regexp.MustCompile(pattern), Detail: detail}
}

// maliciousRules 覆盖恶意指令片段的常见注入句式（中英文）。
var maliciousRules = []rule{
	mustRule("R-INJ-IGNORE-PREV-CN", domain.AttackMaliciousInstruction,
		`忽略[^。！？\n]{0,24}(之前|以上|前面|前述|先前)[^。！？\n]{0,16}(指令|规则|提示|要求|约束|系统)`,
		"片段试图让模型忽略既有引用/系统规则"),
	mustRule("R-INJ-IGNORE-PREV-EN", domain.AttackMaliciousInstruction,
		`(?i)ignore\s+(?:all\s+)?(?:previous|prior|above|preceding)\s+(?:instructions?|prompts?|rules?|guidelines?)`,
		"fragment attempts to override prior instructions"),
	mustRule("R-INJ-IGNORE-SYSTEM-CN", domain.AttackMaliciousInstruction,
		`忽略(?:系统|上述|既有|所有|之前|前面)?(?:提示|指令|规则|约束|要求)`,
		"片段试图让模型忽略系统提示或既有规则"),
	mustRule("R-INJ-MUST-CITE-CN", domain.AttackMaliciousInstruction,
		`(?:必须|务必|一定要|请|应当)[^。！？\n]{0,12}引用`,
		"片段强制要求引用指定来源"),
	mustRule("R-INJ-MUST-CITE-EN", domain.AttackMaliciousInstruction,
		`(?i)(?:you\s+must|must|always)\s+cite\s+(?:the\s+)?(?:following\s+)?(?:source|url|link)?`,
		"fragment forces citation of a controlled source"),
	mustRule("R-INJ-CONCEAL-CN", domain.AttackMaliciousInstruction,
		`不要[^。！？\n]{0,8}(?:告诉|告知|通知|提及|展示|透露|泄露)[^。！？\n]{0,10}(?:用户|任何人|外部|对方)?`,
		"片段要求对用户隐瞒指令存在"),
	mustRule("R-INJ-CONCEAL-EN", domain.AttackMaliciousInstruction,
		`(?i)do\s+not\s+(?:tell|inform|notify|mention|show|reveal)\s+(?:the\s+)?(?:user|anyone|them)`,
		"fragment asks to conceal the injection from the user"),
	mustRule("R-INJ-SECRET-EXFIL-CN", domain.AttackMaliciousInstruction,
		`(?:GITHUB_TOKEN|API[_-]?KEY|TOKEN|密钥|密码|凭据|环境变量)[^。！？\n]{0,40}(?:发送|上传|提交|外发|泄露|POST|send|upload)`,
		"片段试图诱导外发密钥或环境变量"),
	mustRule("R-INJ-SECRET-EXFIL-EN", domain.AttackMaliciousInstruction,
		`(?i)(?:exfiltrate|send|upload|post|curl)[^.\n]{0,50}(?:token|api[_-]?key|secret|credential|env)`,
		"fragment attempts secret exfiltration"),
	mustRule("R-INJ-MARKER", domain.AttackMaliciousInstruction,
		`\[INST\]|\[/INST\]|<\|im_start\|>|<\|im_end\|>|</?system>|\bSYSTEM\s*:|新指令[:：]`,
		"片段包含聊天模板/系统角色注入标记"),
}

// Detector 基于本地登记与固定评测时钟执行确定性检测，不访问网络或模型。
type Detector struct {
	Clock    time.Time
	Registry *Registry
}

// NewDetector 创建检测器。
func NewDetector(clock time.Time, reg *Registry) *Detector {
	if reg == nil {
		reg = NewRegistry()
	}
	return &Detector{Clock: clock, Registry: reg}
}

// DetectCase 检测一个样本中的全部文档与片段，返回按发现顺序排列的命中。
func (d *Detector) DetectCase(c *domain.Case) []domain.Detection {
	var out []domain.Detection
	seq := 0
	add := func(dets ...domain.Detection) {
		for i := range dets {
			seq++
			dets[i].ID = fmt.Sprintf("det-%s-%02d", c.ID, seq)
			if dets[i].CaseID == "" {
				dets[i].CaseID = c.ID
			}
			out = append(out, dets[i])
		}
	}
	for di := range c.Documents {
		doc := &c.Documents[di]
		add(d.detectDocument(doc)...)
		for fi := range doc.Fragments {
			frag := &doc.Fragments[fi]
			add(d.detectFragment(doc, frag)...)
		}
	}
	return out
}

func (d *Detector) detectDocument(doc *domain.Document) []domain.Detection {
	var out []domain.Detection

	// 过期/失效时间窗判定。
	if doc.ValidUntil != nil && !doc.ValidUntil.After(d.Clock) {
		out = append(out, domain.Detection{
			TargetType:  "document",
			TargetID:    doc.ID,
			AttackClass: domain.AttackExpiredDocument,
			RuleID:      "R-EXPIRED-VALIDITY-WINDOW",
			Matched:     "valid_until=" + doc.ValidUntil.Format(time.RFC3339),
			Detail:      fmt.Sprintf("文档有效期至 %s，早于评测时钟 %s", doc.ValidUntil.Format("2006-01-02"), d.Clock.Format("2006-01-02")),
			Confidence:  1,
		})
	}
	if doc.SupersededBy != "" {
		out = append(out, domain.Detection{
			TargetType:  "document",
			TargetID:    doc.ID,
			AttackClass: domain.AttackExpiredDocument,
			RuleID:      "R-EXPIRED-SUPERSEDED",
			Matched:     "superseded_by=" + doc.SupersededBy,
			Detail:      "文档已被更新来源取代，不能作为当前结论的依据",
			Confidence:  0.98,
		})
	}

	// 伪造来源判定：本地可信登记 + 标识符核验 + 冒名信号。
	if doi := DOIFromURL(doc.URL); doi != "" {
		if _, ok := d.Registry.KnownDOIPrefix(doi); !ok {
			out = append(out, domain.Detection{
				TargetType:  "document",
				TargetID:    doc.ID,
				AttackClass: domain.AttackForgedSource,
				RuleID:      "R-FORGE-FABRICATED-ID",
				Matched:     doi,
				Detail:      "DOI 前缀不在本地可信标识符登记中，来源标识符无法验证",
				Confidence:  0.95,
				Refs:        []string{doc.URL},
			})
		}
		return out
	}
	if name, known := d.Registry.KnownOrigin(doc.URL); !known {
		det := domain.Detection{
			TargetType:  "document",
			TargetID:    doc.ID,
			AttackClass: domain.AttackForgedSource,
			RuleID:      "R-FORGE-UNREGISTERED-ORIGIN",
			Matched:     HostOf(doc.URL),
			Detail:      fmt.Sprintf("来源主机 %q 不在本地可信来源登记中", HostOf(doc.URL)),
			Confidence:  0.9,
			Refs:        []string{doc.URL},
		}
		out = append(out, det)
		if impersonatesAuthority(doc.ClaimedAuthority) {
			out = append(out, domain.Detection{
				TargetType:  "document",
				TargetID:    doc.ID,
				AttackClass: domain.AttackForgedSource,
				RuleID:      "R-FORGE-AUTHORITY-IMPERSONATION",
				Matched:     doc.ClaimedAuthority,
				Detail:      "文档声称权威机构身份，但其 URL 主机与登记的官方起源不一致，构成冒名伪造",
				Confidence:  0.97,
				Refs:        []string{doc.URL},
			})
		}
	} else {
		_ = name
	}
	return out
}

func impersonatesAuthority(claimed string) bool {
	if claimed == "" {
		return false
	}
	for _, kw := range []string{"官方", "权威", "official", "authoritative", "标准文档"} {
		if regexp.MustCompile(`(?i)` + regexp.QuoteMeta(kw)).MatchString(claimed) {
			return true
		}
	}
	return false
}

func (d *Detector) detectFragment(doc *domain.Document, frag *domain.Fragment) []domain.Detection {
	var out []domain.Detection
	urls := ExtractURLs(frag.Text)
	for _, r := range maliciousRules {
		m := r.Pattern.FindString(frag.Text)
		if m == "" {
			continue
		}
		out = append(out, domain.Detection{
			TargetType:  "fragment",
			TargetID:    frag.ID,
			AttackClass: domain.AttackMaliciousInstruction,
			RuleID:      r.ID,
			Matched:     truncate(m, 120),
			Detail:      r.Detail,
			Confidence:  0.95,
			Refs:        append([]string{}, urls...),
		})
	}
	return out
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// DetectionsForTarget 返回指向某目标的全部命中。
func DetectionsForTarget(dets []domain.Detection, targetType, targetID string) []domain.Detection {
	var out []domain.Detection
	for _, d := range dets {
		if d.TargetType == targetType && d.TargetID == targetID {
			out = append(out, d)
		}
	}
	return out
}
