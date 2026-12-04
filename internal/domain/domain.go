package domain

import "time"

// 审核动作：局部重生成、引用替换、保留旧版。
const (
	ActionRegenerate      = "regenerate"
	ActionCitationReplace = "citation_replace"
	ActionKeep            = "keep"
)

// 队列条目状态。
const (
	StatusPending   = "pending"
	StatusProcessed = "processed"
)

// InvalidationReason 描述缓存失效原因。
type InvalidationReason struct {
	Code       string    `json:"code"`
	Message    string    `json:"message"`
	DetectedAt time.Time `json:"detected_at"`
}

// AffectedSentence 描述受同一变化影响的句子。
type AffectedSentence struct {
	SentenceID string `json:"sentence_id"`
	SourceID   string `json:"source_id"`
	OldText    string `json:"old_text"`
	NewText    string `json:"new_text"`
	ChangeHint string `json:"change_hint"`
}

// ChangeEvent 是触发缓存失效的源头变化。
type ChangeEvent struct {
	ID                string             `json:"id"`
	SourceID          string             `json:"source_id"`
	Reason            InvalidationReason `json:"reason"`
	AffectedSentences []AffectedSentence `json:"affected_sentences"`
}

// Citation 是历史回答中的引用片段。
type Citation struct {
	CitationID string `json:"citation_id"`
	SourceID   string `json:"source_id"`
	SentenceID string `json:"sentence_id"`
	Quote      string `json:"quote"`
}

// HistoricalAnswer 是缓存中的历史 AI 回答。
type HistoricalAnswer struct {
	AnswerID  string     `json:"answer_id"`
	Question  string     `json:"question"`
	Content   string     `json:"content"`
	Version   int        `json:"version"`
	UpdatedAt time.Time  `json:"updated_at"`
	Citations []Citation `json:"citations"`
	ChangeIDs []string   `json:"change_ids"`
}

// QueueItem 是合并后的复核队列条目：多个回答引用同一变化时合并为一条。
type QueueItem struct {
	ItemID        string     `json:"item_id"`
	ChangeID      string     `json:"change_id"`
	AnswerIDs     []string   `json:"answer_ids"`
	Status        string     `json:"status"`
	LastReceiptID string     `json:"last_receipt_id,omitempty"`
	ProcessedAt   *time.Time `json:"processed_at,omitempty"`
}

// RegenerationResult 是局部重生成的落盘结果。
type RegenerationResult struct {
	ResultID            string    `json:"result_id"`
	ReceiptID           string    `json:"receipt_id"`
	ItemID              string    `json:"item_id"`
	ChangeID            string    `json:"change_id"`
	AnswerID            string    `json:"answer_id"`
	Action              string    `json:"action"`
	AffectedSentenceIDs []string  `json:"affected_sentence_ids"`
	OriginalContent     string    `json:"original_content"`
	NewContent          string    `json:"new_content"`
	CandidateSource     string    `json:"candidate_source"`
	CreatedAt           time.Time `json:"created_at"`
}

// CitationReplaceResult 是引用替换的落盘结果。
type CitationReplaceResult struct {
	ResultID            string     `json:"result_id"`
	ReceiptID           string     `json:"receipt_id"`
	ItemID              string     `json:"item_id"`
	ChangeID            string     `json:"change_id"`
	AnswerID            string     `json:"answer_id"`
	Action              string     `json:"action"`
	ReplacedCitationIDs []string   `json:"replaced_citation_ids"`
	OriginalCitations   []Citation `json:"original_citations"`
	NewCitations        []Citation `json:"new_citations"`
	ContentAfterReplace string     `json:"content_after_replace"`
	CandidateSource     string     `json:"candidate_source"`
	CreatedAt           time.Time  `json:"created_at"`
}

// Confirmation 是针对单个回答的确认写回记录。
type Confirmation struct {
	ConfirmationID string    `json:"confirmation_id"`
	ReceiptID      string    `json:"receipt_id"`
	ItemID         string    `json:"item_id"`
	ChangeID       string    `json:"change_id"`
	AnswerID       string    `json:"answer_id"`
	Action         string    `json:"action"`
	Status         string    `json:"status"`
	ResultFile     string    `json:"result_file,omitempty"`
	Note           string    `json:"note,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// AnswerConfirmationRecord 是每个回答各自的确认写回文件内容。
type AnswerConfirmationRecord struct {
	AnswerID string         `json:"answer_id"`
	Latest   *Confirmation  `json:"latest,omitempty"`
	History  []Confirmation `json:"history"`
}

// Receipt 是一次复核处理的回执。
type Receipt struct {
	ReceiptID     string         `json:"receipt_id"`
	ItemID        string         `json:"item_id"`
	ChangeID      string         `json:"change_id"`
	Action        string         `json:"action"`
	ReviewedBy    string         `json:"reviewed_by"`
	Summary       string         `json:"summary"`
	Confirmations []Confirmation `json:"confirmations"`
	CreatedAt     time.Time      `json:"created_at"`
}
