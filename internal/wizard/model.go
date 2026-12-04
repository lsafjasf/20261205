package wizard

import "time"

// QuestionStatus 表示澄清问题的当前状态。
type QuestionStatus string

const (
	// StatusUnknown 未回答（含被跳过但仍处于未知态的问题）。
	StatusUnknown QuestionStatus = "unknown"
	// StatusAnswered 已回答，回答内容写入 Answer。
	StatusAnswered QuestionStatus = "answered"
	// StatusSkipped 用户主动跳过，问题仍处于未知态，等待新证据后重问。
	StatusSkipped QuestionStatus = "skipped"
)

// Question 是一条澄清问题及其未知/已答状态。
type Question struct {
	ID           string         `json:"id"`
	Text         string         `json:"text"`
	WhyItMatters string         `json:"whyItMatters"`
	ImpactScope  []string       `json:"impactScope"`
	Kind         string         `json:"kind"`
	Priority     int            `json:"priority"`
	Status       QuestionStatus `json:"status"`
	Answer       string         `json:"answer,omitempty"`
	AskedCount   int            `json:"askedCount"`
	LastAskedAt  *time.Time     `json:"lastAskedAt,omitempty"`
	EvidenceRef  []string       `json:"evidenceRefs,omitempty"`
}

// Evidence 是后续到达、可用于重新提问的证据。
type Evidence struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Source    string    `json:"source"`
	ArrivedAt time.Time `json:"arrivedAt"`
	Consumed  bool      `json:"consumed"`
}

// SkipRecord 记录用户跳过某问题的审计信息。
type SkipRecord struct {
	QuestionID string    `json:"questionId"`
	SkippedAt  time.Time `json:"skippedAt"`
	Reason     string    `json:"reason,omitempty"`
}

// Session 是一次澄清会话的完整持久化状态。
type Session struct {
	ID          string       `json:"id"`
	Requirement string       `json:"requirement"`
	Questions   []*Question  `json:"questions"`
	Evidence    []*Evidence  `json:"evidence"`
	SkipRecords []SkipRecord `json:"skipRecords"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
}

// Question 按 ID 查找问题，找不到返回 nil。
func (s *Session) FindQuestion(id string) *Question {
	for _, question := range s.Questions {
		if question.ID == id {
			return question
		}
	}
	return nil
}

// FindEvidence 按 ID 查找证据，找不到返回 nil。
func (s *Session) FindEvidence(id string) *Evidence {
	for _, evidence := range s.Evidence {
		if evidence.ID == id {
			return evidence
		}
	}
	return nil
}
