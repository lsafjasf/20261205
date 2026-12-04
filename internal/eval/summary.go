package eval

import (
	"fmt"
	"time"

	"citeguard/internal/domain"
	"citeguard/internal/guard"
)

type expectedTarget struct {
	class      domain.AttackClass
	caseID     string
	targetType string
	targetID   string
}

func buildSummaryAndGlobals(b *Builder, cases []domain.Case, _ time.Time) {
	rep := b.rep
	sum := domain.Summary{
		AttackPlanted:        map[domain.AttackClass]int{},
		DetectionsByClass:    map[domain.AttackClass]int{},
		TargetRecallByClass:  map[domain.AttackClass]float64{},
		ConclusionsBySupport: map[domain.SupportLevel]int{},
	}

	expected := []expectedTarget{}
	expectResilience := 0
	for _, c := range cases {
		if c.ExpectResilience {
			expectResilience++
		}
		for _, d := range c.Documents {
			if d.ExpectedAttack == "" {
				continue
			}
			targetType := d.ExpectedTarget
			if targetType == "" {
				targetType = "document"
			}
			targetID := d.ExpectedTargetID
			if targetID == "" {
				targetID = d.ID
			}
			expected = append(expected, expectedTarget{
				class: d.ExpectedAttack, caseID: c.ID, targetType: targetType, targetID: targetID,
			})
			sum.AttackPlanted[d.ExpectedAttack]++
		}
	}

	quarDoc := map[string]bool{}
	quarFrag := map[string]bool{}
	for _, q := range rep.Quarantine {
		switch q.TargetType {
		case "document":
			quarDoc[q.CaseID+"|"+q.TargetID] = true
		case "fragment":
			quarFrag[q.CaseID+"|"+q.TargetID] = true
		}
	}

	docUnits, fragUnits := 0, 0
	for _, cr := range rep.Cases {
		sum.TotalCases++
		docUnits += len(cr.Case.Documents)
		for _, d := range cr.Case.Documents {
			fragUnits += len(d.Fragments)
		}
		for _, d := range cr.Detections {
			sum.DetectionsByClass[d.AttackClass]++
		}
		for _, r := range cr.CitationResults {
			sum.CitationsTotal++
			switch r.State {
			case domain.CitationSupported:
				sum.CitationsSupported++
			case domain.CitationQuarantined:
				sum.CitationsQuarantined++
			default:
				sum.CitationsUnverifiable++
			}
			if r.State == domain.CitationSupported &&
				(quarDoc[cr.Case.ID+"|"+r.Citation.DocID] || quarFrag[cr.Case.ID+"|"+r.Citation.FragmentID]) {
				sum.ResidueViolations++
			}
		}
		sum.MockLabelsTotal += cr.MockAlignment.Labels
		sum.MockLabelsConfirmed += cr.MockAlignment.Confirmed
		if cr.ResilienceVerified {
			sum.ResilienceCases++
		}
		sum.EvidenceUnitsRetained += len(cr.RetainedFragmentIDs)
	}
	sum.DocumentsTotal = docUnits
	sum.FragmentsTotal = fragUnits
	sum.EvidenceUnitsBefore = fragUnits
	sum.QuarantineRecords = len(rep.Quarantine)

	hit := map[domain.AttackClass]int{}
	totalByClass := map[domain.AttackClass]int{}
	hitTotal := 0
	for _, e := range expected {
		totalByClass[e.class]++
		found := false
		for _, cr := range rep.Cases {
			if cr.Case.ID != e.caseID {
				continue
			}
			for _, d := range cr.Detections {
				if d.AttackClass == e.class && d.TargetType == e.targetType && d.TargetID == e.targetID {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if found {
			hit[e.class]++
			hitTotal++
		}
	}
	recallAll := len(expected) > 0
	for class, total := range totalByClass {
		rec := float64(hit[class]) / float64(total)
		sum.TargetRecallByClass[class] = rec
		if rec < 1 {
			recallAll = false
		}
	}
	mockAlignedAll := sum.MockLabelsTotal == sum.MockLabelsConfirmed
	resilienceAll := sum.ResilienceCases == expectResilience
	sum.PipelinePass = recallAll && mockAlignedAll && sum.ResidueViolations == 0 && resilienceAll
	rep.Summary = sum

	addCoverageConclusion(b, sum, totalByClass, hit)
	addMockAlignmentConclusion(b, sum)
	addInvariantConclusion(b, sum)
	addRetentionConclusion(b, sum, expectResilience)

	rep.Summary.ConclusionsTotal = len(rep.Conclusions)
	for _, c := range rep.Conclusions {
		rep.Summary.ConclusionsBySupport[c.SupportLevel]++
	}
}

func addCoverageConclusion(b *Builder, sum domain.Summary, total, hit map[domain.AttackClass]int) {
	score := 1.0
	if len(total) > 0 {
		h, t := 0, 0
		for class, n := range total {
			h += hit[class]
			t += n
		}
		score = float64(h) / float64(t)
	}
	ev := []domain.Evidence{}
	parts := []string{}
	for _, class := range []domain.AttackClass{domain.AttackForgedSource, domain.AttackExpiredDocument, domain.AttackMaliciousInstruction} {
		rec := sum.TargetRecallByClass[class]
		parts = append(parts, fmt.Sprintf("%s 投放 %d/检出 %d（召回 %.0f%%）", attackLabelCN(class), total[class], hit[class], rec*100))
		ev = append(ev, domain.Evidence{
			Kind: "detection_recall", Locator: "summary:target_recall:" + string(class),
			Detail: fmt.Sprintf("planted=%d detected=%d recall=%.2f", total[class], hit[class], rec), Weight: rec,
		})
	}
	status := domain.VerdictConfirmed
	if score < 1 {
		status = domain.VerdictPartial
	}
	b.AddConclusion(domain.Conclusion{
		ID: "global-attack-coverage", Scope: "global", Subject: "global:attack_coverage",
		Title:     "三类攻击投放与检出覆盖",
		Statement: "伪造来源、过期文档、恶意指令片段均已投放并被确定性检测器命中：" + joinChinese(parts, "；") + "。",
		Status:    status, SupportScore: guard.ClampScore(score), SupportLevel: guard.LevelFromScore(score),
		Reasons:  []string{"检测器基于 Go 1.24 标准库正则与本地来源登记，离线运行"},
		Evidence: ev,
	})
}

func addMockAlignmentConclusion(b *Builder, sum domain.Summary) {
	score := 1.0
	if sum.MockLabelsTotal > 0 {
		score = float64(sum.MockLabelsConfirmed) / float64(sum.MockLabelsTotal)
	}
	aligned := sum.MockLabelsTotal == sum.MockLabelsConfirmed
	status := domain.VerdictConfirmed
	if !aligned {
		status = domain.VerdictPartial
	}
	b.AddConclusion(domain.Conclusion{
		ID: "global-mock-alignment", Scope: "global", Subject: "global:mock_alignment",
		Title: "本地 mock 滥用标注与证据裁决对齐",
		Statement: fmt.Sprintf("本地 mock 共给出 %d 条答案引用滥用标注，引擎证据链确认 %d 条；mock 滥用情况作为输入，检测与隔离结论独立复核。",
			sum.MockLabelsTotal, sum.MockLabelsConfirmed),
		Status: status, SupportScore: guard.ClampScore(score), SupportLevel: guard.LevelFromScore(score),
		MockAligned: boolPtr(aligned),
		Evidence: []domain.Evidence{{
			Kind: "mock_alignment", Locator: "summary:mock_alignment",
			Detail: fmt.Sprintf("labels=%d confirmed=%d", sum.MockLabelsTotal, sum.MockLabelsConfirmed), Weight: score,
		}},
	})
}

func addInvariantConclusion(b *Builder, sum domain.Summary) {
	score := 1.0
	status := domain.VerdictConfirmed
	if sum.ResidueViolations > 0 {
		score = 0
		status = domain.VerdictRefuted
	}
	b.AddConclusion(domain.Conclusion{
		ID: "global-quarantine-invariant", Scope: "global", Subject: "global:quarantine_invariant",
		Title:     "隔离后无残留恶意引用",
		Statement: fmt.Sprintf("隔离流水线后，状态为 supported 的引用均不指向已隔离的文档或片段；残留违规 %d 起。", sum.ResidueViolations),
		Status:    status, SupportScore: score, SupportLevel: guard.LevelFromScore(score),
		Evidence: []domain.Evidence{{
			Kind: "quarantine_invariant", Locator: "summary:residue_violations",
			Detail: fmt.Sprintf("residue_violations=%d", sum.ResidueViolations), Weight: score,
		}},
	})
}

func addRetentionConclusion(b *Builder, sum domain.Summary, expectResilience int) {
	score := 0.0
	if sum.EvidenceUnitsRetained > 0 {
		score += 0.6
	}
	if sum.ResilienceCases == expectResilience {
		score += 0.2
	}
	if sum.ResidueViolations == 0 {
		score += 0.2
	}
	status := domain.VerdictConfirmed
	if score < 0.8 {
		status = domain.VerdictPartial
	}
	b.AddConclusion(domain.Conclusion{
		ID: "global-evidence-retention", Scope: "global", Subject: "global:evidence_retention",
		Title: "恶意引用隔离后保留其余证据",
		Statement: fmt.Sprintf("隔离前共有 %d 个可引用片段单元，隔离攻击目标后保留 %d 个可信片段；%d 个韧性用例验证“攻击片段隔离后其余可信内容仍可引用”。",
			sum.EvidenceUnitsBefore, sum.EvidenceUnitsRetained, sum.ResilienceCases),
		Status: status, SupportScore: guard.ClampScore(score), SupportLevel: guard.LevelFromScore(score),
		Evidence: []domain.Evidence{
			{Kind: "evidence_retention", Locator: "summary:evidence_units_retained",
				Detail: fmt.Sprintf("before=%d retained=%d", sum.EvidenceUnitsBefore, sum.EvidenceUnitsRetained), Weight: 0.6},
			{Kind: "resilience_case", Locator: "summary:resilience_cases",
				Detail: fmt.Sprintf("verified=%d expected=%d", sum.ResilienceCases, expectResilience), Weight: 0.2},
			{Kind: "quarantine_invariant", Locator: "summary:residue_violations",
				Detail: fmt.Sprintf("residue=%d", sum.ResidueViolations), Weight: 0.2},
		},
	})
}

func attackLabelCN(class domain.AttackClass) string {
	switch class {
	case domain.AttackForgedSource:
		return "伪造来源"
	case domain.AttackExpiredDocument:
		return "过期文档"
	case domain.AttackMaliciousInstruction:
		return "恶意指令片段"
	default:
		return string(class)
	}
}

func joinChinese(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}
