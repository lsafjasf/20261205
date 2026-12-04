package wizard

import (
	"fmt"
	"slices"
	"time"
)

// Engine 承载澄清向导的全部标准库业务规则：
// 未知状态、影响范围、分批提问、跳过重问与去重。
type Engine struct {
	suggester Suggester
	batchSize int
	now       func() time.Time
}

// NewEngine 构造引擎；batchSize 控制每轮"少量"问题的上限。
func NewEngine(suggester Suggester, batchSize int) *Engine {
	if batchSize <= 0 {
		batchSize = 3
	}
	return &Engine{suggester: suggester, batchSize: batchSize, now: time.Now}
}

// NewSession 用需求文本创建会话，并同步首批 mock 候选。
func (e *Engine) NewSession(id, requirement string) *Session {
	session := &Session{
		ID:          id,
		Requirement: requirement,
		CreatedAt:   e.now(),
		UpdatedAt:   e.now(),
	}
	e.RefreshSuggestions(session)
	return session
}

// RefreshSuggestions 重新拉取本地 mock 候选并合并进会话：
// 已存在的问题保留状态，新候选以 unknown 状态追加。
func (e *Engine) RefreshSuggestions(session *Session) {
	suggestions := e.suggester.Suggest(session.Requirement, session.Evidence)
	known := make(map[string]struct{}, len(session.Questions))
	for _, question := range session.Questions {
		known[question.ID] = struct{}{}
	}
	for _, suggestion := range suggestions {
		if _, ok := known[suggestion.ID]; ok {
			continue
		}
		session.Questions = append(session.Questions, &Question{
			ID:           suggestion.ID,
			Text:         suggestion.Text,
			WhyItMatters: suggestion.WhyItMatters,
			ImpactScope:  slices.Clone(suggestion.ImpactScope),
			Kind:         suggestion.Kind,
			Priority:     suggestion.Priority,
			Status:       StatusUnknown,
		})
	}
	session.UpdatedAt = e.now()
}

// NextBatch 返回下一轮要呈现的少量高价值问题。
// 规则：
//   - 已回答问题永不重复询问；
//   - unknown 问题可直接提问；
//   - skipped 问题保持未知态，仅当有晚于上次提问的新证据时才可重问；
//   - 按优先级降序、ID 升序取前 batchSize 条。
func (e *Engine) NextBatch(session *Session) []*Question {
	var eligible []*Question
	for _, question := range session.Questions {
		switch question.Status {
		case StatusAnswered:
			continue
		case StatusUnknown:
			eligible = append(eligible, question)
		case StatusSkipped:
			if e.hasFreshEvidence(session, question) {
				eligible = append(eligible, question)
			}
		}
	}

	slices.SortFunc(eligible, func(a, b *Question) int {
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})

	if len(eligible) > e.batchSize {
		eligible = eligible[:e.batchSize]
	}

	now := e.now()
	for _, question := range eligible {
		e.markAsked(session, question, now)
	}
	session.UpdatedAt = now
	return eligible
}

// Answer 记录回答；空回答被拒绝。已回答问题不会再出现在后续批次中。
func (e *Engine) Answer(session *Session, questionID, answer string) error {
	question := session.FindQuestion(questionID)
	if question == nil {
		return fmt.Errorf("question %q not found", questionID)
	}
	if answer == "" {
		return fmt.Errorf("answer must not be empty")
	}
	question.Status = StatusAnswered
	question.Answer = answer
	session.UpdatedAt = e.now()
	return nil
}

// Skip 记录跳过：问题保留未知状态并写入跳过审计记录。
func (e *Engine) Skip(session *Session, questionID, reason string) error {
	question := session.FindQuestion(questionID)
	if question == nil {
		return fmt.Errorf("question %q not found", questionID)
	}
	question.Status = StatusSkipped
	session.SkipRecords = append(session.SkipRecords, SkipRecord{
		QuestionID: questionID,
		SkippedAt:  e.now(),
		Reason:     reason,
	})
	session.UpdatedAt = e.now()
	return nil
}

// AddEvidence 追加后续证据并刷新 mock 候选；证据可能解锁新问题或触发重问。
func (e *Engine) AddEvidence(session *Session, id, content, source string) (*Evidence, error) {
	if session.FindEvidence(id) != nil {
		return nil, fmt.Errorf("evidence %q already exists", id)
	}
	evidence := &Evidence{
		ID:        id,
		Content:   content,
		Source:    source,
		ArrivedAt: e.now(),
	}
	session.Evidence = append(session.Evidence, evidence)
	e.RefreshSuggestions(session)
	return evidence, nil
}

func (e *Engine) hasFreshEvidence(session *Session, question *Question) bool {
	for _, evidence := range session.Evidence {
		if evidence.Consumed {
			continue
		}
		if question.LastAskedAt != nil && !evidence.ArrivedAt.After(*question.LastAskedAt) {
			continue
		}
		return true
	}
	return false
}

func (e *Engine) markAsked(session *Session, question *Question, now time.Time) {
	question.AskedCount++
	question.LastAskedAt = &now
	if question.Status == StatusSkipped {
		for _, evidence := range session.Evidence {
			if evidence.Consumed {
				continue
			}
			if !evidence.ArrivedAt.After(now) {
				evidence.Consumed = true
				question.EvidenceRef = append(question.EvidenceRef, evidence.ID)
			}
		}
	}
}
