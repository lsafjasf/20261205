package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"reviewqueue/internal/domain"
	"reviewqueue/internal/mock"
	"reviewqueue/internal/store"
)

func testRepo() *Repository {
	return &Repository{
		Changes: []domain.ChangeEvent{
			{
				ID:       "chg-1",
				SourceID: "doc-1",
				Reason: domain.InvalidationReason{
					Code: "SOURCE_UPDATED", Message: "来源文档更新",
				},
				AffectedSentences: []domain.AffectedSentence{
					{SentenceID: "s1", SourceID: "doc-1", OldText: "旧句子", NewText: "新句子"},
				},
			},
			{
				ID:       "chg-2",
				SourceID: "doc-2",
				Reason: domain.InvalidationReason{
					Code: "POLICY_REPLACED", Message: "策略替换",
				},
				AffectedSentences: []domain.AffectedSentence{
					{SentenceID: "s2", SourceID: "doc-2", OldText: "旧策略", NewText: "新策略"},
				},
			},
		},
		Answers: []domain.HistoricalAnswer{
			{
				AnswerID: "ans-a", Content: "旧句子内容", Version: 1,
				Citations: []domain.Citation{
					{CitationID: "c-a", SourceID: "doc-1", SentenceID: "s1", Quote: "旧句子"},
				},
				ChangeIDs: []string{"chg-1"},
			},
			{
				AnswerID: "ans-b", Content: "另一段旧句子内容", Version: 2,
				Citations: []domain.Citation{
					{CitationID: "c-b", SourceID: "doc-1", SentenceID: "s1", Quote: "旧句子"},
					{CitationID: "c-keep", SourceID: "doc-1", SentenceID: "s9", Quote: "不受影响"},
				},
				ChangeIDs: []string{"chg-1"},
			},
			{
				AnswerID: "ans-c", Content: "策略回答", Version: 1,
				Citations: []domain.Citation{
					{CitationID: "c-c", SourceID: "doc-2", SentenceID: "s2", Quote: "旧策略"},
				},
				ChangeIDs: []string{"chg-2"},
			},
		},
	}
}

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	root := t.TempDir()
	st := store.New(root)
	if err := st.EnsureDirs(); err != nil {
		t.Fatalf("ensure dirs: %v", err)
	}

	fixture := `{"candidates":[
		{"answer_id":"ans-a","change_id":"chg-1","new_content":"新句子内容",
		 "new_citations":[{"citation_id":"c-a-v2","source_id":"doc-1","sentence_id":"s1","quote":"新句子"}],
		 "source":"local-mock-fixture"},
		{"answer_id":"ans-b","change_id":"chg-1","new_content":"另一段新句子内容",
		 "new_citations":[{"citation_id":"c-b-v3","source_id":"doc-1","sentence_id":"s1","quote":"新句子"}],
		 "source":"local-mock-fixture"}
	]}`
	if err := os.WriteFile(filepath.Join(st.SeedDir(), "mock_candidates.json"),
		[]byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	provider, err := mock.NewProvider(st.SeedDir())
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	return New(st, provider), st
}

func TestBuildQueueMergesAnswersSharingChange(t *testing.T) {
	items := BuildQueue(testRepo())
	if len(items) != 2 {
		t.Fatalf("expected 2 merged items, got %d", len(items))
	}
	first := items[0]
	if first.ChangeID != "chg-1" || len(first.AnswerIDs) != 2 {
		t.Fatalf("chg-1 should merge ans-a and ans-b, got %+v", first)
	}
	if first.AnswerIDs[0] != "ans-a" || first.AnswerIDs[1] != "ans-b" {
		t.Fatalf("answer ids should be sorted, got %v", first.AnswerIDs)
	}
	if items[1].ChangeID != "chg-2" || len(items[1].AnswerIDs) != 1 {
		t.Fatalf("chg-2 should contain only ans-c, got %+v", items[1])
	}
}

func TestRegenerateWritesResultAndPerAnswerConfirmations(t *testing.T) {
	svc, st := newTestService(t)
	repo := testRepo()
	if _, err := svc.InitQueue(repo); err != nil {
		t.Fatalf("init queue: %v", err)
	}

	receipt, err := svc.ProcessReview(repo, ReviewInput{
		ItemID: "item-001", Action: domain.ActionRegenerate, ReviewedBy: "r1",
	})
	if err != nil {
		t.Fatalf("process review: %v", err)
	}
	if len(receipt.Confirmations) != 2 {
		t.Fatalf("expected 2 confirmations, got %d", len(receipt.Confirmations))
	}

	for _, answerID := range []string{"ans-a", "ans-b"} {
		record, err := st.LoadAnswerConfirmation(answerID)
		if err != nil {
			t.Fatalf("confirmation for %s: %v", answerID, err)
		}
		if record.Latest == nil || record.Latest.Action != domain.ActionRegenerate {
			t.Fatalf("unexpected latest confirmation for %s: %+v", answerID, record.Latest)
		}
		if record.Latest.ReceiptID != receipt.ReceiptID {
			t.Fatalf("confirmation receipt mismatch for %s", answerID)
		}
		if record.Latest.ResultFile == "" {
			t.Fatalf("regenerate must point at a JSON result file for %s", answerID)
		}
	}

	item, _, err := svc.GetItem("item-001")
	if err != nil {
		t.Fatalf("get item: %v", err)
	}
	if item.Status != domain.StatusProcessed || item.LastReceiptID != receipt.ReceiptID {
		t.Fatalf("item not marked processed: %+v", item)
	}

	persistedReceipt, err := st.LoadReceipt(receipt.ReceiptID)
	if err != nil || persistedReceipt.Summary == "" {
		t.Fatalf("receipt not persisted: %v", err)
	}
}

func TestCitationReplaceReplacesOnlyAffectedCitations(t *testing.T) {
	svc, st := newTestService(t)
	repo := testRepo()
	if _, err := svc.InitQueue(repo); err != nil {
		t.Fatalf("init queue: %v", err)
	}

	receipt, err := svc.ProcessReview(repo, ReviewInput{
		ItemID: "item-001", Action: domain.ActionCitationReplace, ReviewedBy: "r1",
	})
	if err != nil {
		t.Fatalf("process review: %v", err)
	}

	confirmation := receipt.Confirmations[1]
	if confirmation.AnswerID != "ans-b" {
		t.Fatalf("expected second confirmation for ans-b, got %s", confirmation.AnswerID)
	}

	var result domain.CitationReplaceResult
	if err := store.ReadJSON(filepath.Join(st.Root(), confirmation.ResultFile), &result); err != nil {
		t.Fatalf("read citation result: %v", err)
	}
	if len(result.ReplacedCitationIDs) != 1 || result.ReplacedCitationIDs[0] != "c-b" {
		t.Fatalf("only c-b should be replaced, got %v", result.ReplacedCitationIDs)
	}
	foundKept := false
	for _, citation := range result.NewCitations {
		if citation.CitationID == "c-keep" {
			foundKept = true
		}
	}
	if !foundKept {
		t.Fatalf("unaffected citation c-keep must be retained, got %+v", result.NewCitations)
	}
	if result.ContentAfterReplace != "另一段新句子内容" {
		t.Fatalf("content replacement failed: %q", result.ContentAfterReplace)
	}
}

func TestKeepWritesConfirmationsWithoutResultFile(t *testing.T) {
	svc, st := newTestService(t)
	repo := testRepo()
	if _, err := svc.InitQueue(repo); err != nil {
		t.Fatalf("init queue: %v", err)
	}

	receipt, err := svc.ProcessReview(repo, ReviewInput{
		ItemID: "item-001", Action: domain.ActionKeep, ReviewedBy: "r1", Note: "仍准确",
	})
	if err != nil {
		t.Fatalf("process review: %v", err)
	}
	for _, confirmation := range receipt.Confirmations {
		if confirmation.ResultFile != "" {
			t.Fatalf("keep action must not write result file, got %s", confirmation.ResultFile)
		}
		record, err := st.LoadAnswerConfirmation(confirmation.AnswerID)
		if err != nil {
			t.Fatalf("load confirmation: %v", err)
		}
		if record.Latest.Note != "仍准确" {
			t.Fatalf("note not written back: %+v", record.Latest)
		}
	}
}

func TestProcessedItemRejectsSecondReview(t *testing.T) {
	svc, _ := newTestService(t)
	repo := testRepo()
	if _, err := svc.InitQueue(repo); err != nil {
		t.Fatalf("init queue: %v", err)
	}
	if _, err := svc.ProcessReview(repo, ReviewInput{
		ItemID: "item-001", Action: domain.ActionKeep, ReviewedBy: "r1",
	}); err != nil {
		t.Fatalf("first review: %v", err)
	}
	_, err := svc.ProcessReview(repo, ReviewInput{
		ItemID: "item-001", Action: domain.ActionRegenerate, ReviewedBy: "r1",
	})
	if !errors.Is(err, ErrItemProcessed) {
		t.Fatalf("expected ErrItemProcessed, got %v", err)
	}
}

func TestInvalidActionRejected(t *testing.T) {
	svc, _ := newTestService(t)
	repo := testRepo()
	if _, err := svc.InitQueue(repo); err != nil {
		t.Fatalf("init queue: %v", err)
	}
	_, err := svc.ProcessReview(repo, ReviewInput{ItemID: "item-001", Action: "bogus"})
	if !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("expected ErrInvalidAction, got %v", err)
	}
}
