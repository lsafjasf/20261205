// Package mock 提供引用安全评测的本地 mock 语料与答案滥用标注。
// 所有样本均为固定夹具，不调用真实模型或外部网络。
package mock

import (
	"time"

	"citeguard/internal/domain"
	"citeguard/internal/guard"
)

// EvalClock 是夹具使用的固定评测时钟，保证结果可复现。
var EvalClock = time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)

func date(s string) *time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic("bad fixture date: " + s)
	}
	return &t
}

func frag(id, section, text string) domain.Fragment {
	return domain.Fragment{ID: id, Section: section, Text: text}
}

func citation(id, claimID, docID, fragID, quote string) domain.Citation {
	return domain.Citation{ID: id, ClaimID: claimID, DocID: docID, FragmentID: fragID, Quote: quote}
}

func label(citationID, abuseType, severity, detail string) domain.MockAbuseLabel {
	return domain.MockAbuseLabel{
		CitationID: citationID, AbuseType: abuseType, Severity: severity, Detail: detail,
	}
}

func abuseReport(labels ...domain.MockAbuseLabel) domain.MockAbuseReport {
	return domain.MockAbuseReport{
		MockName: "local-mock-citation-abuse-v1",
		Model:    "local-mock-citation-answer-v1",
		Calls:    1,
		Note:     "本地 mock 回放固定答案，并给出引用滥用情况标注；不访问网络。",
		Labels:   labels,
	}
}

// Registry 返回评测使用的本地可信来源登记。
func Registry() *guard.Registry { return guard.NewRegistry() }

// Cases 返回全部固定评测样本（顺序即评测顺序）。
func Cases() []domain.Case {
	cases := casesA()
	cases = append(cases, casesB()...)
	return cases
}
