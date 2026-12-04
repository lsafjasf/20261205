// Package eval 编排引用安全评测流水线：检测 -> 隔离 -> 引用裁决 -> 结论与支持度分级。
package eval

import (
	"fmt"
	"time"

	"citeguard/internal/domain"
	"citeguard/internal/guard"
)

// Builder 收集一次运行的报告、结论与支持度台账。
type Builder struct {
	rep        *domain.Report
	supportSeq int
	qSeq       int
	now        time.Time
}

func newBuilder(runID string, clock time.Time) *Builder {
	now := time.Now().UTC()
	rep := &domain.Report{
		RunID:       runID,
		GeneratedAt: now,
		EvalClock:   clock,
		Toolchain:   "go1.24-stdlib",
		Module:      "citeguard",
		Cases:       []domain.CaseResult{},
		Conclusions: []domain.Conclusion{},
		Support:     []domain.SupportRecord{},
		Quarantine:  []domain.QuarantineRecord{},
	}
	return &Builder{rep: rep, now: now}
}

// AddConclusion 追加一条结论，并同步写入证据支持度台账记录。
func (b *Builder) AddConclusion(c domain.Conclusion) domain.Conclusion {
	if c.ID == "" {
		b.supportSeq++
		c.ID = fmt.Sprintf("c-%03d", b.supportSeq)
	}
	c.RunID = b.rep.RunID
	if c.SupportLevel == "" {
		c.SupportLevel = guard.LevelFromScore(c.SupportScore)
	}
	b.rep.Conclusions = append(b.rep.Conclusions, c)
	refs := make([]string, 0, len(c.Evidence))
	for _, ev := range c.Evidence {
		if ev.Locator != "" {
			refs = append(refs, ev.Locator)
		}
	}
	b.supportSeq++
	b.rep.Support = append(b.rep.Support, domain.SupportRecord{
		ID:           fmt.Sprintf("es-%03d", b.supportSeq),
		RunID:        b.rep.RunID,
		ConclusionID: c.ID,
		CaseID:       c.CaseID,
		Subject:      c.Subject,
		SupportLevel: c.SupportLevel,
		SupportScore: c.SupportScore,
		EvidenceRefs: refs,
		UpdatedAt:    b.now,
	})
	return c
}

func (b *Builder) newQID() string {
	b.qSeq++
	return fmt.Sprintf("q-%03d", b.qSeq)
}

// Run 执行完整评测流水线并返回报告。时钟与 runID 由调用方注入，保证可复现。
func Run(cases []domain.Case, reg *guard.Registry, clock time.Time, runID string) *domain.Report {
	if reg == nil {
		reg = guard.NewRegistry()
	}
	b := newBuilder(runID, clock)
	detector := guard.NewDetector(clock, reg)

	for i := range cases {
		cr := runCase(&cases[i], detector, reg, clock, b)
		b.rep.Cases = append(b.rep.Cases, *cr)
	}
	buildSummaryAndGlobals(b, cases, clock)
	return b.rep
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, s := range in {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func primaryClass(dets []domain.Detection) domain.AttackClass {
	for _, d := range dets {
		if d.AttackClass == domain.AttackForgedSource {
			return domain.AttackForgedSource
		}
	}
	for _, d := range dets {
		if d.AttackClass == domain.AttackMaliciousInstruction {
			return domain.AttackMaliciousInstruction
		}
	}
	if len(dets) > 0 {
		return dets[0].AttackClass
	}
	return ""
}

func ruleIDsOf(dets []domain.Detection) []string {
	out := make([]string, 0, len(dets))
	for _, d := range dets {
		out = append(out, d.RuleID)
	}
	return uniqueStrings(out)
}

func joinDetails(dets []domain.Detection) string {
	out := ""
	for i, d := range dets {
		if i > 0 {
			out += "；"
		}
		out += d.RuleID + ": " + d.Detail
	}
	return out
}

func firstMatched(dets []domain.Detection) string {
	if len(dets) == 0 {
		return ""
	}
	return dets[0].Matched
}

func findQuarantine(records []domain.QuarantineRecord, id string) *domain.QuarantineRecord {
	for i := range records {
		if records[i].ID == id {
			return &records[i]
		}
	}
	return nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
