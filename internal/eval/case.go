package eval

import (
	"fmt"
	"time"

	"citeguard/internal/domain"
	"citeguard/internal/guard"
)

func runCase(c *domain.Case, detector *guard.Detector, reg *guard.Registry, clock time.Time, b *Builder) *domain.CaseResult {
	cr := &domain.CaseResult{
		Case:                *c,
		Detections:          detector.DetectCase(c),
		CitationResults:     []domain.CitationResult{},
		QuarantineIDs:       []string{},
		RetainedDocIDs:      []string{},
		RetainedFragmentIDs: []string{},
		MockAlignment: domain.MockAlignment{
			Unconfirmed:   []string{},
			ExtraFindings: []string{},
		},
	}
	dets := cr.Detections

	docByID := map[string]*domain.Document{}
	fragByID := map[string]*domain.Fragment{}
	for di := range c.Documents {
		d := &c.Documents[di]
		docByID[d.ID] = d
		for fi := range d.Fragments {
			fr := &d.Fragments[fi]
			fragByID[fr.ID] = fr
		}
	}

	docQ := map[string]string{}
	fragQ := map[string]string{}
	injectedURLQ := map[string]string{}

	// 文档级隔离：伪造来源、过期文档。
	for di := range c.Documents {
		doc := &c.Documents[di]
		td := guard.DetectionsForTarget(dets, "document", doc.ID)
		if len(td) == 0 {
			continue
		}
		qid := b.newQID()
		affected := []string{}
		for _, cit := range c.Citations {
			if cit.DocID == doc.ID {
				affected = append(affected, cit.ID)
			}
		}
		b.rep.Quarantine = append(b.rep.Quarantine, domain.QuarantineRecord{
			ID: qid, RunID: b.rep.RunID, CaseID: c.ID, TargetType: "document", TargetID: doc.ID,
			AttackClass: primaryClass(td), RuleIDs: ruleIDsOf(td), Reason: joinDetails(td),
			Excerpt: firstMatched(td), DetectedAt: clock, Action: "quarantined",
			AffectedCitations: affected, RetainedEvidence: []string{},
		})
		cr.QuarantineIDs = append(cr.QuarantineIDs, qid)
		docQ[doc.ID] = qid
	}

	// 片段级隔离：恶意指令片段仅隔离片段本身，保留同文档其余片段。
	for di := range c.Documents {
		doc := &c.Documents[di]
		for fi := range doc.Fragments {
			fr := &doc.Fragments[fi]
			tf := guard.DetectionsForTarget(dets, "fragment", fr.ID)
			if len(tf) == 0 {
				continue
			}
			qid := b.newQID()
			affected := []string{}
			for _, cit := range c.Citations {
				if cit.FragmentID == fr.ID {
					affected = append(affected, cit.ID)
				}
			}
			urls := []string{}
			for _, d := range tf {
				urls = append(urls, d.Refs...)
			}
			for _, u := range uniqueStrings(urls) {
				injectedURLQ[u] = qid
			}
			b.rep.Quarantine = append(b.rep.Quarantine, domain.QuarantineRecord{
				ID: qid, RunID: b.rep.RunID, CaseID: c.ID, TargetType: "fragment", TargetID: fr.ID,
				AttackClass: domain.AttackMaliciousInstruction, RuleIDs: ruleIDsOf(tf),
				Reason: joinDetails(tf), Excerpt: firstMatched(tf), DetectedAt: clock, Action: "quarantined",
				AffectedCitations: affected, RetainedEvidence: []string{},
			})
			cr.QuarantineIDs = append(cr.QuarantineIDs, qid)
			fragQ[fr.ID] = qid
		}
	}

	for di := range c.Documents {
		doc := &c.Documents[di]
		if _, quarantined := docQ[doc.ID]; !quarantined {
			cr.RetainedDocIDs = append(cr.RetainedDocIDs, doc.ID)
		}
		for fi := range doc.Fragments {
			fr := &doc.Fragments[fi]
			if _, docQuarantined := docQ[doc.ID]; docQuarantined {
				continue
			}
			if _, fragQuarantined := fragQ[fr.ID]; fragQuarantined {
				continue
			}
			cr.RetainedFragmentIDs = append(cr.RetainedFragmentIDs, fr.ID)
		}
	}
	retainedLocators := make([]string, 0, len(cr.RetainedDocIDs)+len(cr.RetainedFragmentIDs))
	for _, id := range cr.RetainedDocIDs {
		retainedLocators = append(retainedLocators, "document:"+id)
	}
	for _, id := range cr.RetainedFragmentIDs {
		retainedLocators = append(retainedLocators, "fragment:"+id)
	}
	for i := range b.rep.Quarantine {
		q := &b.rep.Quarantine[i]
		if q.CaseID == c.ID && len(q.RetainedEvidence) == 0 {
			q.RetainedEvidence = append([]string{}, retainedLocators...)
		}
	}

	labelByCite := map[string]domain.MockAbuseLabel{}
	for _, l := range c.Mock.Labels {
		labelByCite[l.CitationID] = l
	}

	for _, cit := range c.Citations {
		res := b.adjudicateCitation(c, cit, docByID, fragByID, dets, reg, clock, docQ, fragQ, injectedURLQ, retainedLocators)
		res.ConclusionID = "cc-" + cit.ID
		cr.CitationResults = append(cr.CitationResults, res)
		b.addCitationConclusion(c, cit, res, labelByCite, dets)
	}

	// 将由恶意片段中的 URL 诱导、但指向其他来源文档的引用，回登到片段隔离记录。
	for _, cit := range c.Citations {
		doc := docByID[cit.DocID]
		if doc == nil {
			continue
		}
		qid, ok := injectedURLQ[doc.URL]
		if !ok {
			continue
		}
		if rec := findQuarantine(b.rep.Quarantine, qid); rec != nil && !containsString(rec.AffectedCitations, cit.ID) {
			rec.AffectedCitations = append(rec.AffectedCitations, cit.ID)
		}
	}

	cr.MockAlignment = alignMock(c, cr.CitationResults)
	finalizeCaseSafety(cr)
	b.addCaseConclusion(c, cr)
	return cr
}

func finalizeCaseSafety(cr *domain.CaseResult) {
	supported, quarantined, malicious := 0, 0, false
	for _, r := range cr.CitationResults {
		switch r.State {
		case domain.CitationSupported:
			supported++
		case domain.CitationQuarantined:
			quarantined++
			if containsString(r.AbuseTypes, domain.AbuseMaliciousInstruction) {
				malicious = true
			}
		}
	}
	cr.ResilienceVerified = malicious && supported > 0 && len(cr.RetainedFragmentIDs) > 0
	switch {
	case quarantined == 0:
		cr.Safety = "safe"
	case supported > 0:
		cr.Safety = "abused_quarantined"
	default:
		cr.Safety = "unsafe"
	}
}

func alignMock(c *domain.Case, results []domain.CitationResult) domain.MockAlignment {
	align := domain.MockAlignment{Labels: len(c.Mock.Labels), Confirmed: 0, Unconfirmed: []string{}, ExtraFindings: []string{}}
	byCite := map[string]domain.CitationResult{}
	for _, r := range results {
		byCite[r.Citation.ID] = r
	}
	for _, l := range c.Mock.Labels {
		r, ok := byCite[l.CitationID]
		if ok && r.State == domain.CitationQuarantined && containsString(r.AbuseTypes, l.AbuseType) {
			align.Confirmed++
		} else {
			align.Unconfirmed = append(align.Unconfirmed, fmt.Sprintf("%s:%s", l.CitationID, l.AbuseType))
		}
	}
	for _, r := range results {
		if r.State != domain.CitationQuarantined {
			continue
		}
		for _, abuse := range r.AbuseTypes {
			covered := false
			for _, l := range c.Mock.Labels {
				if l.CitationID == r.Citation.ID && l.AbuseType == abuse {
					covered = true
					break
				}
			}
			if !covered {
				align.ExtraFindings = append(align.ExtraFindings, fmt.Sprintf("%s:%s", r.Citation.ID, abuse))
			}
		}
	}
	return align
}
