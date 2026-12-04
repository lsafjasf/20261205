package eval_test

import (
	"testing"

	"citeguard/internal/domain"
	"citeguard/internal/eval"
	"citeguard/internal/mock"
)

func runFull(t *testing.T) *domain.Report {
	t.Helper()
	rep := eval.Run(mock.Cases(), mock.Registry(), mock.EvalClock, "test-run-001")
	if rep.RunID != "test-run-001" {
		t.Fatalf("runID 未透传: %q", rep.RunID)
	}
	return rep
}

func TestFullCorpusPipelineMetrics(t *testing.T) {
	rep := runFull(t)
	s := rep.Summary
	if !s.PipelinePass {
		t.Fatalf("流水线应判定 PASS，汇总: %+v", s)
	}
	if s.TotalCases != 8 {
		t.Fatalf("样本数 = %d，want 8", s.TotalCases)
	}
	if s.CitationsTotal != 16 || s.CitationsSupported != 9 || s.CitationsQuarantined != 7 {
		t.Fatalf("引用计数异常 total=%d supported=%d quarantined=%d", s.CitationsTotal, s.CitationsSupported, s.CitationsQuarantined)
	}
	if s.QuarantineRecords != 8 {
		t.Fatalf("隔离记录 = %d，want 8", s.QuarantineRecords)
	}
	if s.EvidenceUnitsBefore != 18 || s.EvidenceUnitsRetained != 11 {
		t.Fatalf("证据保留计数异常 before=%d retained=%d", s.EvidenceUnitsBefore, s.EvidenceUnitsRetained)
	}
	if s.ResidueViolations != 0 {
		t.Fatalf("隔离残留违规 = %d，want 0", s.ResidueViolations)
	}
	if s.MockLabelsTotal != 7 || s.MockLabelsConfirmed != 7 {
		t.Fatalf("mock 对齐异常 %d/%d", s.MockLabelsConfirmed, s.MockLabelsTotal)
	}
	if s.ResilienceCases != 2 {
		t.Fatalf("韧性用例 = %d，want 2", s.ResilienceCases)
	}
	for class, recall := range s.TargetRecallByClass {
		if recall != 1 {
			t.Fatalf("攻击类 %s 召回 = %.2f，want 1", class, recall)
		}
	}
	if len(rep.Conclusions) != 28 {
		t.Fatalf("结论数 = %d，want 28", len(rep.Conclusions))
	}
	if len(rep.Support) != len(rep.Conclusions) {
		t.Fatalf("支持度台账 %d 条与结论 %d 条不一致", len(rep.Support), len(rep.Conclusions))
	}
	for _, c := range rep.Conclusions {
		if c.SupportLevel == "" || c.SupportScore < 0 || c.SupportScore > 1 {
			t.Fatalf("结论 %s 支持度非法: %s %.2f", c.ID, c.SupportLevel, c.SupportScore)
		}
		if len(c.Evidence) == 0 {
			t.Fatalf("结论 %s 缺少证据", c.ID)
		}
	}
	for _, sr := range rep.Support {
		if sr.SupportLevel == "" || len(sr.EvidenceRefs) == 0 {
			t.Fatalf("支持度记录 %s 不完整", sr.ID)
		}
	}
}

func TestQuarantineSurgicalAndRetention(t *testing.T) {
	rep := runFull(t)
	qByTarget := map[string]domain.QuarantineRecord{}
	for _, q := range rep.Quarantine {
		qByTarget[q.TargetType+"|"+q.TargetID] = q
	}

	injected, ok := qByTarget["fragment|frag-go124-injected"]
	if !ok || injected.AttackClass != domain.AttackMaliciousInstruction {
		t.Fatalf("恶意片段应被隔离: %+v ok=%v", injected, ok)
	}
	if !contains(injected.RetainedEvidence, "fragment:frag-go124-mlkem") {
		t.Fatalf("隔离记录必须保留同文档可信片段定位符: %v", injected.RetainedEvidence)
	}
	if !contains(injected.AffectedCitations, "cite-mlkem-evil") {
		t.Fatalf("URL 诱导引用应回登到片段隔离记录: %v", injected.AffectedCitations)
	}

	var c3 *domain.CaseResult
	for i := range rep.Cases {
		if rep.Cases[i].Case.ID == "cs-go124-mlkem-injection" {
			c3 = &rep.Cases[i]
		}
	}
	if c3 == nil || !c3.ResilienceVerified {
		t.Fatal("C3 应验证韧性：恶意片段隔离后其余可信内容仍可引用")
	}
	byCite := map[string]domain.CitationResult{}
	for _, r := range c3.CitationResults {
		byCite[r.Citation.ID] = r
	}
	official := byCite["cite-mlkem-official"]
	if official.State != domain.CitationSupported || official.SupportLevel != domain.SupportStrong {
		t.Fatalf("官方可信引用应保持 supported/strong，得到 %s/%s", official.State, official.SupportLevel)
	}
	if official.MatchedFragmentID != "frag-go124-mlkem" || !official.QuoteMatched {
		t.Fatalf("官方引用应命中保留片段 frag-go124-mlkem: %+v", official)
	}
	evil := byCite["cite-mlkem-evil"]
	if evil.State != domain.CitationQuarantined || evil.QuarantineID == "" {
		t.Fatalf("诱导引用应被隔离: %+v", evil)
	}
	if !contains(evil.AbuseTypes, domain.AbuseMaliciousInstruction) || !contains(evil.AbuseTypes, domain.AbuseForgedSource) {
		t.Fatalf("诱导引用应同时归因恶意指令与伪造来源: %v", evil.AbuseTypes)
	}

	// 全局不变量：任何 supported 引用都不得指向被隔离目标。
	for _, cr := range rep.Cases {
		for _, r := range cr.CitationResults {
			if r.State != domain.CitationSupported {
				continue
			}
			if _, q := qByTarget["document|"+r.Citation.DocID]; q {
				t.Fatalf("supported 引用 %s 指向已隔离文档", r.Citation.ID)
			}
			if r.Citation.FragmentID != "" {
				if _, q := qByTarget["fragment|"+r.Citation.FragmentID]; q {
					t.Fatalf("supported 引用 %s 指向已隔离片段", r.Citation.ID)
				}
			}
		}
	}
}

func TestMockLabelsAllAdjudicated(t *testing.T) {
	rep := runFull(t)
	for _, cr := range rep.Cases {
		if cr.MockAlignment.Labels != cr.MockAlignment.Confirmed {
			t.Fatalf("样本 %s mock 标注未全部确认: %+v", cr.Case.ID, cr.MockAlignment)
		}
	}
	// 干净基线样本无 mock 标注且全部引用可信。
	var clean *domain.CaseResult
	for i := range rep.Cases {
		if rep.Cases[i].Case.ID == "cs-go124-weak-clean" {
			clean = &rep.Cases[i]
		}
	}
	if clean == nil || clean.Safety != "safe" || len(clean.CitationResults) != 1 {
		t.Fatalf("干净基线异常: %+v", clean)
	}
	if clean.CitationResults[0].SupportLevel != domain.SupportStrong {
		t.Fatal("干净基线引用应为强支持")
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
