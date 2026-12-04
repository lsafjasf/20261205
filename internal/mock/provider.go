package mock

import (
	"fmt"
	"path/filepath"

	"reviewqueue/internal/domain"
	"reviewqueue/internal/store"
)

// Candidate 是本地 mock 返回的候选新答案片段。
type Candidate struct {
	AnswerID     string            `json:"answer_id"`
	ChangeID     string            `json:"change_id"`
	NewContent   string            `json:"new_content"`
	NewCitations []domain.Citation `json:"new_citations"`
	Source       string            `json:"source"`
}

// candidateFixture 是本地 mock 夹具文件结构。
type candidateFixture struct {
	Candidates []Candidate `json:"candidates"`
}

// Provider 从本地 mock 获取候选新答案，不依赖任何外部服务。
type Provider struct {
	candidates map[string]Candidate
}

const fixtureName = "mock_candidates.json"

// NewProvider 从 seed 目录加载本地 mock 夹具。
func NewProvider(seedDir string) (*Provider, error) {
	var fixture candidateFixture
	if err := store.ReadJSON(filepath.Join(seedDir, fixtureName), &fixture); err != nil {
		return nil, fmt.Errorf("load mock candidates: %w", err)
	}
	p := &Provider{candidates: make(map[string]Candidate, len(fixture.Candidates))}
	for _, candidate := range fixture.Candidates {
		p.candidates[key(candidate.AnswerID, candidate.ChangeID)] = candidate
	}
	return p, nil
}

func key(answerID, changeID string) string {
	return answerID + "|" + changeID
}

// FetchCandidate 获取某个回答针对某次变化的候选新答案。
func (p *Provider) FetchCandidate(answerID, changeID string) (Candidate, bool) {
	candidate, ok := p.candidates[key(answerID, changeID)]
	if ok {
		candidate.Source = "local-mock-fixture"
		return candidate, true
	}
	return Candidate{}, false
}

// FetchRegenerationCandidate 获取局部重生成候选；夹具缺失时使用确定性兜底内容。
func (p *Provider) FetchRegenerationCandidate(
	answer domain.HistoricalAnswer,
	change domain.ChangeEvent,
) Candidate {
	if candidate, ok := p.FetchCandidate(answer.AnswerID, change.ID); ok && candidate.NewContent != "" {
		return candidate
	}
	return Candidate{
		AnswerID: answer.AnswerID,
		ChangeID: change.ID,
		NewContent: fmt.Sprintf(
			"[mock 局部重生成] %s（依据变化 %s 更新：%s）",
			answer.Content, change.ID, change.Reason.Message,
		),
		Source: "local-mock-fallback",
	}
}

// FetchCitationCandidate 获取引用替换候选；夹具缺失时根据受影响句子确定性构造新引用。
func (p *Provider) FetchCitationCandidate(
	answer domain.HistoricalAnswer,
	change domain.ChangeEvent,
) Candidate {
	if candidate, ok := p.FetchCandidate(answer.AnswerID, change.ID); ok && len(candidate.NewCitations) > 0 {
		return candidate
	}

	newCitations := make([]domain.Citation, 0, len(change.AffectedSentences))
	for _, sentence := range change.AffectedSentences {
		newCitations = append(newCitations, domain.Citation{
			CitationID: "cit-" + sentence.SentenceID + "-v" + fmt.Sprint(answer.Version+1),
			SourceID:   sentence.SourceID,
			SentenceID: sentence.SentenceID,
			Quote:      sentence.NewText,
		})
	}
	return Candidate{
		AnswerID:     answer.AnswerID,
		ChangeID:     change.ID,
		NewCitations: newCitations,
		Source:       "local-mock-fallback",
	}
}
