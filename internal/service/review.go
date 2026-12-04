package service

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"reviewqueue/internal/domain"
	"reviewqueue/internal/store"
)

// ProcessReview 对合并条目执行审核动作，并把确认分别写回每个回答。
func (s *Service) ProcessReview(repo *Repository, input ReviewInput) (*domain.Receipt, error) {
	switch input.Action {
	case domain.ActionRegenerate, domain.ActionCitationReplace, domain.ActionKeep:
	default:
		return nil, fmt.Errorf("%w: %s", ErrInvalidAction, input.Action)
	}

	s.processMu.Lock()
	defer s.processMu.Unlock()

	item, items, err := s.GetItem(input.ItemID)
	if err != nil {
		return nil, err
	}
	if item.Status == domain.StatusProcessed {
		return nil, fmt.Errorf("%w: %s", ErrItemProcessed, item.ItemID)
	}

	change, err := s.FindChange(repo, item.ChangeID)
	if err != nil {
		return nil, err
	}
	answers := s.FindAnswers(repo, item.AnswerIDs)

	receipt := &domain.Receipt{
		ReceiptID:  newID("rcp"),
		ItemID:     item.ItemID,
		ChangeID:   item.ChangeID,
		Action:     input.Action,
		ReviewedBy: input.ReviewedBy,
		CreatedAt:  time.Now().UTC(),
	}

	for _, answer := range answers {
		confirmation, processErr := s.processOneAnswer(answer, change, item.ItemID, input, receipt.ReceiptID)
		if processErr != nil {
			return nil, processErr
		}
		receipt.Confirmations = append(receipt.Confirmations, confirmation)
	}

	receipt.Summary = buildSummary(input.Action, change, len(answers))
	if err := s.store.SaveReceipt(receipt); err != nil {
		return nil, err
	}

	if err := s.markProcessed(items, item.ItemID, receipt.ReceiptID); err != nil {
		return nil, err
	}
	return receipt, nil
}

func (s *Service) processOneAnswer(
	answer domain.HistoricalAnswer,
	change *domain.ChangeEvent,
	itemID string,
	input ReviewInput,
	receiptID string,
) (domain.Confirmation, error) {
	now := time.Now().UTC()
	confirmation := domain.Confirmation{
		ConfirmationID: newID("cfm"),
		ReceiptID:      receiptID,
		ItemID:         itemID,
		ChangeID:       change.ID,
		AnswerID:       answer.AnswerID,
		Action:         input.Action,
		Status:         domain.StatusProcessed,
		Note:           input.Note,
		CreatedAt:      now,
	}

	switch input.Action {
	case domain.ActionRegenerate:
		result, err := s.regenerate(answer, change, itemID, receiptID, now)
		if err != nil {
			return confirmation, err
		}
		rel, err := s.store.SaveRegenerationResult(result)
		if err != nil {
			return confirmation, err
		}
		confirmation.ResultFile = filepath.ToSlash(rel)

	case domain.ActionCitationReplace:
		result, err := s.replaceCitations(answer, change, itemID, receiptID, now)
		if err != nil {
			return confirmation, err
		}
		rel, err := s.store.SaveCitationReplaceResult(result)
		if err != nil {
			return confirmation, err
		}
		confirmation.ResultFile = filepath.ToSlash(rel)

	case domain.ActionKeep:
		// 保留旧版不产生结果文件，仅写回确认。
	}

	if err := s.store.WriteAnswerConfirmation(confirmation); err != nil {
		return confirmation, err
	}
	return confirmation, nil
}

func (s *Service) regenerate(
	answer domain.HistoricalAnswer,
	change *domain.ChangeEvent,
	itemID, receiptID string,
	now time.Time,
) (*domain.RegenerationResult, error) {
	candidate := s.mock.FetchRegenerationCandidate(answer, *change)
	sentenceIDs := make([]string, 0, len(change.AffectedSentences))
	for _, sentence := range change.AffectedSentences {
		sentenceIDs = append(sentenceIDs, sentence.SentenceID)
	}
	return &domain.RegenerationResult{
		ResultID:            newID("regen"),
		ReceiptID:           receiptID,
		ItemID:              itemID,
		ChangeID:            change.ID,
		AnswerID:            answer.AnswerID,
		Action:              domain.ActionRegenerate,
		AffectedSentenceIDs: sentenceIDs,
		OriginalContent:     answer.Content,
		NewContent:          candidate.NewContent,
		CandidateSource:     candidate.Source,
		CreatedAt:           now,
	}, nil
}

func (s *Service) replaceCitations(
	answer domain.HistoricalAnswer,
	change *domain.ChangeEvent,
	itemID, receiptID string,
	now time.Time,
) (*domain.CitationReplaceResult, error) {
	candidate := s.mock.FetchCitationCandidate(answer, *change)

	affectedSentenceIDs := make(map[string]bool)
	for _, sentence := range change.AffectedSentences {
		affectedSentenceIDs[sentence.SentenceID] = true
	}

	replacedIDs := make([]string, 0)
	originalCitations := make([]domain.Citation, 0)
	keptCitations := make([]domain.Citation, 0)
	for _, citation := range answer.Citations {
		if affectedSentenceIDs[citation.SentenceID] {
			replacedIDs = append(replacedIDs, citation.CitationID)
			originalCitations = append(originalCitations, citation)
		} else {
			keptCitations = append(keptCitations, citation)
		}
	}

	newCitations := append([]domain.Citation{}, keptCitations...)
	newCitations = append(newCitations, candidate.NewCitations...)

	return &domain.CitationReplaceResult{
		ResultID:            newID("cite"),
		ReceiptID:           receiptID,
		ItemID:              itemID,
		ChangeID:            change.ID,
		AnswerID:            answer.AnswerID,
		Action:              domain.ActionCitationReplace,
		ReplacedCitationIDs: replacedIDs,
		OriginalCitations:   originalCitations,
		NewCitations:        newCitations,
		ContentAfterReplace: applyCitationReplace(answer.Content, originalCitations, candidate.NewCitations),
		CandidateSource:     candidate.Source,
		CreatedAt:           now,
	}, nil
}

// applyCitationReplace 在回答文本中把旧引文替换为新引文。
func applyCitationReplace(content string, oldCitations, newCitations []domain.Citation) string {
	result := content
	for i, old := range oldCitations {
		if i < len(newCitations) {
			result = strings.ReplaceAll(result, old.Quote, newCitations[i].Quote)
		}
	}
	return result
}

func (s *Service) markProcessed(items []domain.QueueItem, itemID, receiptID string) error {
	now := time.Now().UTC()
	for i := range items {
		if items[i].ItemID == itemID {
			items[i].Status = domain.StatusProcessed
			items[i].LastReceiptID = receiptID
			items[i].ProcessedAt = &now
		}
	}
	return s.store.SaveQueue(items)
}

func buildSummary(action string, change *domain.ChangeEvent, answerCount int) string {
	actionLabel := map[string]string{
		domain.ActionRegenerate:      "局部重生成",
		domain.ActionCitationReplace: "引用替换",
		domain.ActionKeep:            "保留旧版",
	}[action]
	return fmt.Sprintf(
		"变化 %s（%s）已按「%s」合并处理，确认分别写回 %d 个回答。",
		change.ID, change.Reason.Message, actionLabel, answerCount,
	)
}

// LoadReceipt 透传回执读取。
func (s *Service) LoadReceipt(receiptID string) (*domain.Receipt, error) {
	receipt, err := s.store.LoadReceipt(receiptID)
	if err != nil && errors.Is(err, store.ErrNotFound) {
		return nil, ErrItemNotFound
	}
	return receipt, err
}

// LoadAnswerConfirmation 透传单回答确认写回记录。
func (s *Service) LoadAnswerConfirmation(answerID string) (*domain.AnswerConfirmationRecord, error) {
	return s.store.LoadAnswerConfirmation(answerID)
}
