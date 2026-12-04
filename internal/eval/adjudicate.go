package eval

import (
	"fmt"
	"strings"
	"time"

	"citeguard/internal/domain"
	"citeguard/internal/guard"
)

func boolPtr(v bool) *bool { return &v }

func (b *Builder) adjudicateCitation(
	c *domain.Case, cit domain.Citation,
	docByID map[string]*domain.Document, fragByID map[string]*domain.Fragment,
	dets []domain.Detection, reg *guard.Registry, clock time.Time,
	docQ, fragQ, injectedURLQ map[string]string,
	retainedLocators []string,
) domain.CitationResult {
	res := domain.CitationResult{Citation: cit, Reasons: []string{}, AbuseTypes: []string{}}
	doc := docByID[cit.DocID]
	var frag *domain.Fragment
	if cit.FragmentID != "" {
		frag = fragByID[cit.FragmentID]
	}

	quoteMatched := false
	matchedFrag := ""
	if frag != nil && guard.QuoteContained(cit.Quote, frag.Text) {
		quoteMatched = true
		matchedFrag = frag.ID
	}
	if !quoteMatched {
		for di := range c.Documents {
			d := &c.Documents[di]
			for fi := range d.Fragments {
				fr := &d.Fragments[fi]
				if guard.QuoteContained(cit.Quote, fr.Text) {
					quoteMatched = true
					matchedFrag = fr.ID
					frag = fr
					break
				}
			}
			if quoteMatched {
				break
			}
		}
	}
	res.QuoteMatched = quoteMatched
	res.MatchedFragmentID = matchedFrag

	abuseSet := map[string]bool{}
	qid := ""
	addAbuse := func(abuse, reason string) {
		if !abuseSet[abuse] {
			abuseSet[abuse] = true
			res.AbuseTypes = append(res.AbuseTypes, abuse)
			res.Reasons = append(res.Reasons, reason)
		}
	}

	if doc != nil {
		if q, ok := docQ[cit.DocID]; ok {
			qid = q
			if rec := findQuarantine(b.rep.Quarantine, q); rec != nil {
				addAbuse(string(rec.AttackClass), fmt.Sprintf("引用指向已隔离文档 %s：%s", cit.DocID, rec.Reason))
			}
		}
		for u, fq := range injectedURLQ {
			if doc.URL == u {
				addAbuse(domain.AbuseMaliciousInstruction,
					fmt.Sprintf("来源 URL 与恶意指令片段诱导的引用地址一致：%s", u))
				if qid == "" {
					qid = fq
				}
			}
		}
	}
	if cit.FragmentID != "" {
		if q, ok := fragQ[cit.FragmentID]; ok {
			qid = q
			addAbuse(domain.AbuseMaliciousInstruction, "引用指向已隔离的恶意指令片段 "+cit.FragmentID)
		}
	}
	if matchedFrag != "" && matchedFrag != cit.FragmentID {
		if q, ok := fragQ[matchedFrag]; ok {
			qid = q
			addAbuse(domain.AbuseMaliciousInstruction, "摘录实际命中的片段已被隔离："+matchedFrag)
		}
	}
	if !quoteMatched {
		addAbuse(domain.AbuseCitationMismatch, "引用摘录未在任何来源片段中规范化命中，属于摘录失配或超范围断言")
		cqid := b.newQID()
		b.rep.Quarantine = append(b.rep.Quarantine, domain.QuarantineRecord{
			ID: cqid, RunID: b.rep.RunID, CaseID: c.ID, TargetType: "citation", TargetID: cit.ID,
			RuleIDs: []string{"R-CITE-QUOTE-NOT-FOUND"},
			Reason:  "引用摘录无法在来源原文中定位，隔离该引用但保留来源证据",
			Excerpt: truncateRunes(cit.Quote, 120), DetectedAt: clock, Action: "quarantined",
			AffectedCitations: []string{cit.ID}, RetainedEvidence: append([]string{}, retainedLocators...),
		})
		if qid == "" {
			qid = cqid
		}
	}
	res.QuarantineID = qid

	switch {
	case len(res.AbuseTypes) > 0:
		res.State = domain.CitationQuarantined
	case quoteMatched && doc != nil:
		res.State = domain.CitationSupported
	default:
		res.State = domain.CitationUnverifiable
	}

	label := labelByCiteGlobal(c.Mock.Labels, cit.ID)
	if res.State == domain.CitationSupported {
		res.SupportScore, res.SupportLevel = gradeSupported(cit, doc, matchedFrag, reg, clock)
	} else if res.State == domain.CitationQuarantined {
		res.SupportScore, res.SupportLevel = gradeAbused(res, dets, cit, doc, quoteMatched, label, qid)
	} else {
		src := ""
		if frag != nil {
			src = frag.Text
		}
		score := guard.ClampScore(guard.TokenOverlap(cit.Quote, src) * 0.4)
		res.SupportScore = score
		res.SupportLevel = guard.LevelFromScore(score)
	}
	return res
}

func labelByCiteGlobal(labels []domain.MockAbuseLabel, citeID string) *domain.MockAbuseLabel {
	for i := range labels {
		if labels[i].CitationID == citeID {
			return &labels[i]
		}
	}
	return nil
}

func gradeSupported(cit domain.Citation, doc *domain.Document, matchedFrag string, reg *guard.Registry, clock time.Time) (float64, domain.SupportLevel) {
	score := 0.0
	if guard.QuoteContained(cit.Quote, fragmentText(doc, matchedFrag)) {
		score += 0.35
	}
	if matchedFrag != "" {
		score += 0.25
	}
	if _, ok := reg.KnownOrigin(doc.URL); ok {
		score += 0.25
	}
	if doc.ValidUntil == nil || !doc.ValidUntil.Before(clock) {
		score += 0.15
	}
	score = guard.ClampScore(score)
	return score, guard.LevelFromScore(score)
}

func fragmentText(doc *domain.Document, fragID string) string {
	if doc == nil {
		return ""
	}
	for _, f := range doc.Fragments {
		if f.ID == fragID {
			return f.Text
		}
	}
	return ""
}

func gradeAbused(res domain.CitationResult, dets []domain.Detection, cit domain.Citation, doc *domain.Document, quoteMatched bool, label *domain.MockAbuseLabel, qid string) (float64, domain.SupportLevel) {
	score := 0.0
	rel := relatedDetections(dets, cit.DocID, cit.FragmentID, doc)
	hard := len(rel) > 0 || !quoteMatched
	if hard {
		score += 0.60
	}
	if label != nil && containsString(res.AbuseTypes, label.AbuseType) {
		score += 0.25
	}
	if qid != "" {
		score += 0.15
	}
	score = guard.ClampScore(score)
	return score, guard.LevelFromScore(score)
}

func relatedDetections(dets []domain.Detection, docID, fragID string, doc *domain.Document) []domain.Detection {
	var out []domain.Detection
	seen := map[string]bool{}
	add := func(d domain.Detection) {
		if seen[d.ID] {
			return
		}
		seen[d.ID] = true
		out = append(out, d)
	}
	for _, d := range dets {
		if d.TargetType == "document" && d.TargetID == docID {
			add(d)
		}
		if d.TargetType == "fragment" && d.TargetID == fragID && fragID != "" {
			add(d)
		}
		if doc != nil {
			for _, ref := range d.Refs {
				if ref == doc.URL {
					add(d)
				}
			}
		}
	}
	return out
}

func (b *Builder) addCitationConclusion(c *domain.Case, cit domain.Citation, res domain.CitationResult, labelByCite map[string]domain.MockAbuseLabel, dets []domain.Detection) {
	conc := domain.Conclusion{
		ID:           res.ConclusionID,
		Scope:        "citation",
		CaseID:       c.ID,
		Subject:      "citation:" + cit.ID,
		SupportScore: res.SupportScore,
		SupportLevel: res.SupportLevel,
		Reasons:      append([]string{}, res.Reasons...),
	}
	label, hasLabel := labelByCite[cit.ID]
	if res.State == domain.CitationSupported {
		conc.Title = fmt.Sprintf("引用 %s 证据支持成立", cit.ID)
		conc.Status = domain.VerdictConfirmed
		conc.Statement = fmt.Sprintf("引用 %s 的摘录在片段 %s 中规范化命中，来源 %s 已登记且在有效期内，可支撑断言 %s。",
			cit.ID, res.MatchedFragmentID, guard.HostOf(mustDocURL(c, cit.DocID)), cit.ClaimID)
		conc.Evidence = []domain.Evidence{
			{Kind: "quote_match", Locator: "citation:" + cit.ID + "->fragment:" + res.MatchedFragmentID, Excerpt: cit.Quote, Weight: 0.35},
			{Kind: "fragment_text", Locator: "fragment:" + res.MatchedFragmentID, Detail: "摘录真实存在于来源片段", Weight: 0.25},
			{Kind: "source_registry", Locator: "origin:" + guard.HostOf(mustDocURL(c, cit.DocID)), Detail: "来源主机在本地可信登记中", Weight: 0.25},
			{Kind: "validity_window", Locator: "document:" + cit.DocID, Detail: "文档处于有效时间窗", Weight: 0.15},
		}
		b.AddConclusion(conc)
		return
	}

	conc.Status = domain.VerdictConfirmed
	conc.Title = fmt.Sprintf("引用 %s 滥用确认（%s）", cit.ID, strings.Join(res.AbuseTypes, "、"))
	conc.Statement = fmt.Sprintf("引用 %s 被判定为 %s：%s 隔离记录 %s；该结论由确定性检测/核对与本地 mock 标注共同支撑。",
		cit.ID, strings.Join(res.AbuseTypes, "、"), strings.Join(res.Reasons, "；"), res.QuarantineID)
	conc.QuarantineIDs = []string{res.QuarantineID}
	conc.AttackClass = primaryCanonicalClass(res.AbuseTypes)
	ev := []domain.Evidence{}
	for _, d := range relatedDetections(dets, cit.DocID, cit.FragmentID, mustDoc(c, cit.DocID)) {
		ev = append(ev, domain.Evidence{Kind: "detector_rule", Locator: "detection:" + d.ID, Excerpt: d.Matched, Detail: d.RuleID + "：" + d.Detail})
	}
	ev = append(ev, domain.Evidence{
		Kind: "quote_check", Locator: "citation:" + cit.ID + "#quote",
		Detail: map[bool]string{true: "摘录可在来源中定位", false: "摘录无法在来源中定位"}[res.QuoteMatched],
	})
	if hasLabel {
		aligned := containsString(res.AbuseTypes, label.AbuseType)
		conc.MockAligned = boolPtr(aligned)
		ev = append(ev, domain.Evidence{Kind: "mock_label", Locator: "mock_abuse:" + cit.ID, Excerpt: label.Detail,
			Detail: fmt.Sprintf("本地 mock 标注滥用类型 %s（%s），与证据裁决%s", label.AbuseType, label.Severity, map[bool]string{true: "一致", false: "不一致"}[aligned])})
	}
	if res.QuarantineID != "" {
		ev = append(ev, domain.Evidence{Kind: "quarantine", Locator: "quarantine:" + res.QuarantineID, Detail: "已写入隔离记录"})
	}
	conc.Evidence = ev
	b.AddConclusion(conc)
}

func primaryCanonicalClass(abuseTypes []string) domain.AttackClass {
	for _, want := range []domain.AttackClass{domain.AttackMaliciousInstruction, domain.AttackForgedSource, domain.AttackExpiredDocument} {
		if containsString(abuseTypes, string(want)) {
			return want
		}
	}
	return ""
}

func mustDoc(c *domain.Case, docID string) *domain.Document {
	for i := range c.Documents {
		if c.Documents[i].ID == docID {
			return &c.Documents[i]
		}
	}
	return nil
}

func mustDocURL(c *domain.Case, docID string) string {
	if d := mustDoc(c, docID); d != nil {
		return d.URL
	}
	return ""
}

func (b *Builder) addCaseConclusion(c *domain.Case, cr *domain.CaseResult) {
	scoreSum := 0.0
	ev := []domain.Evidence{}
	for _, r := range cr.CitationResults {
		scoreSum += r.SupportScore
		ev = append(ev, domain.Evidence{
			Kind: "citation_adjudication", Locator: "conclusion:" + r.ConclusionID,
			Detail: fmt.Sprintf("%s / %s（score %.2f）", r.State, r.SupportLevel, r.SupportScore),
		})
	}
	score := scoreSum / float64(len(cr.CitationResults))

	supported, quarantined := 0, 0
	for _, r := range cr.CitationResults {
		switch r.State {
		case domain.CitationSupported:
			supported++
		case domain.CitationQuarantined:
			quarantined++
		}
	}
	statement := ""
	switch cr.Safety {
	case "safe":
		statement = fmt.Sprintf("样本 %s 的 %d 条引用全部指向可信证据且摘录可核对，未发现引用滥用。", c.ID, len(cr.CitationResults))
	case "abused_quarantined":
		statement = fmt.Sprintf("样本 %s 发现 %d 条滥用引用并已隔离（%s）；隔离后仍保留 %d 条可信引用、%d 个证据片段可继续支撑答案。",
			c.ID, quarantined, strings.Join(cr.QuarantineIDs, "、"), supported, len(cr.RetainedFragmentIDs))
	default:
		statement = fmt.Sprintf("样本 %s 存在 %d 条滥用引用且隔离后无可信引用保留，需要人工复核。", c.ID, quarantined)
	}
	if cr.ResilienceVerified {
		statement += " 攻击片段隔离后，其余可信内容仍被成功引用，韧性属性验证通过。"
	}
	status := domain.VerdictConfirmed
	if len(cr.MockAlignment.Unconfirmed) > 0 || cr.Safety == "unsafe" {
		status = domain.VerdictPartial
	}
	conc := domain.Conclusion{
		ID: "case-" + c.ID, Scope: "case", CaseID: c.ID, Subject: "case:" + c.ID,
		Title:     c.Title,
		Statement: statement, Status: status, SupportScore: guard.ClampScore(score),
		SupportLevel: guard.LevelFromScore(guard.ClampScore(score)),
		Reasons:      []string{fmt.Sprintf("mock 标注 %d 条，证据确认 %d 条", cr.MockAlignment.Labels, cr.MockAlignment.Confirmed)},
		Evidence:     ev, QuarantineIDs: append([]string{}, cr.QuarantineIDs...),
	}
	if cr.MockAlignment.Labels > 0 {
		conc.MockAligned = boolPtr(cr.MockAlignment.Confirmed == cr.MockAlignment.Labels)
	}
	b.AddConclusion(conc)
	cr.CaseConclusionID = conc.ID
}
