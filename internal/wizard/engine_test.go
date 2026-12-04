package wizard

import (
	"testing"
	"time"
)

type fakeSuggester struct {
	items []Suggestion
}

func (f fakeSuggester) Suggest(_ string, _ []*Evidence) []Suggestion {
	return f.items
}

func newTestEngine(batchSize int, now time.Time) (*Engine, *time.Time) {
	clock := now
	engine := NewEngine(fakeSuggester{items: []Suggestion{
		{ID: "q1", Text: "问题1", Kind: "high_value", Priority: 10},
		{ID: "q2", Text: "问题2", Kind: "high_value", Priority: 20},
		{ID: "q3", Text: "问题3", Kind: "follow_up", Priority: 30},
		{ID: "q4", Text: "问题4", Kind: "follow_up", Priority: 5},
	}}, batchSize)
	engine.now = func() time.Time { return clock }
	return engine, &clock
}

func TestNextBatchLimitsSizeAndOrdersByPriority(t *testing.T) {
	engine, _ := newTestEngine(2, time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC))
	session := engine.NewSession("s1", "需求")

	batch := engine.NextBatch(session)
	if len(batch) != 2 {
		t.Fatalf("batch size = %d, want 2", len(batch))
	}
	if batch[0].ID != "q3" || batch[1].ID != "q2" {
		t.Fatalf("batch order = %s, %s; want q3, q2", batch[0].ID, batch[1].ID)
	}
}

func TestAnsweredQuestionsAreNeverReasked(t *testing.T) {
	engine, _ := newTestEngine(10, time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC))
	session := engine.NewSession("s1", "需求")

	if err := engine.Answer(session, "q1", "答案"); err != nil {
		t.Fatal(err)
	}
	batch := engine.NextBatch(session)
	for _, question := range batch {
		if question.ID == "q1" {
			t.Fatal("answered question q1 appeared in a later batch")
		}
	}
	if session.FindQuestion("q1").Status != StatusAnswered {
		t.Fatalf("q1 status = %s, want answered", session.FindQuestion("q1").Status)
	}
}

func TestAnswerRejectsEmptyInput(t *testing.T) {
	engine, _ := newTestEngine(10, time.Now())
	session := engine.NewSession("s1", "需求")
	if err := engine.Answer(session, "q1", ""); err == nil {
		t.Fatal("empty answer should be rejected")
	}
	if err := engine.Answer(session, "missing", "x"); err == nil {
		t.Fatal("unknown question should be rejected")
	}
}

func TestSkipKeepsUnknownAndBlocksReaskWithoutEvidence(t *testing.T) {
	engine, clock := newTestEngine(10, time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC))
	session := engine.NewSession("s1", "需求")

	if err := engine.Skip(session, "q1", "暂时不清楚"); err != nil {
		t.Fatal(err)
	}
	question := session.FindQuestion("q1")
	if question.Status != StatusSkipped {
		t.Fatalf("status = %s, want skipped", question.Status)
	}
	if len(session.SkipRecords) != 1 || session.SkipRecords[0].QuestionID != "q1" {
		t.Fatalf("skip records = %+v", session.SkipRecords)
	}
	if session.SkipRecords[0].Reason != "暂时不清楚" {
		t.Fatalf("skip reason not persisted: %+v", session.SkipRecords[0])
	}

	*clock = clock.Add(time.Hour)
	batch := engine.NextBatch(session)
	for _, item := range batch {
		if item.ID == "q1" {
			t.Fatal("skipped question must not be reasked without fresh evidence")
		}
	}
}

func TestFreshEvidenceAllowsReaskAndGetsConsumed(t *testing.T) {
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	engine, clock := newTestEngine(10, start)
	session := engine.NewSession("s1", "需求")

	engine.NextBatch(session)
	if err := engine.Skip(session, "q1", ""); err != nil {
		t.Fatal(err)
	}

	*clock = start.Add(time.Hour)
	evidence, err := engine.AddEvidence(session, "ev-1", "新的短信通道约束", "安全评审")
	if err != nil {
		t.Fatal(err)
	}

	batch := engine.NextBatch(session)
	found := false
	for _, item := range batch {
		if item.ID == "q1" {
			found = true
		}
	}
	if !found {
		t.Fatal("skipped question should be reasked after fresh evidence")
	}
	if !evidence.Consumed {
		t.Fatal("evidence should be marked consumed after driving a reask")
	}
	question := session.FindQuestion("q1")
	if len(question.EvidenceRef) != 1 || question.EvidenceRef[0] != "ev-1" {
		t.Fatalf("evidence refs = %v", question.EvidenceRef)
	}

	*clock = clock.Add(time.Hour)
	batch = engine.NextBatch(session)
	for _, item := range batch {
		if item.ID == "q1" {
			t.Fatal("consumed evidence must not trigger another reask")
		}
	}
}

func TestOldEvidenceDoesNotUnlockSkippedQuestion(t *testing.T) {
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	engine, clock := newTestEngine(10, start)
	session := engine.NewSession("s1", "需求")

	engine.NextBatch(session)
	if err := engine.Skip(session, "q1", ""); err != nil {
		t.Fatal(err)
	}

	*clock = start.Add(time.Hour)
	if _, err := engine.AddEvidence(session, "ev-1", "新证据", ""); err != nil {
		t.Fatal(err)
	}
	engine.NextBatch(session)

	*clock = clock.Add(time.Hour)
	batch := engine.NextBatch(session)
	for _, item := range batch {
		if item.ID == "q1" {
			t.Fatal("no new evidence since last ask: question must stay hidden")
		}
	}
}

func TestRefreshSuggestionsPreservesStateAndDedupes(t *testing.T) {
	engine, _ := newTestEngine(10, time.Now())
	session := engine.NewSession("s1", "需求")
	if err := engine.Answer(session, "q1", "已回答"); err != nil {
		t.Fatal(err)
	}

	engine.RefreshSuggestions(session)
	if len(session.Questions) != 4 {
		t.Fatalf("questions = %d, want 4 (no duplicates)", len(session.Questions))
	}
	if session.FindQuestion("q1").Status != StatusAnswered ||
		session.FindQuestion("q1").Answer != "已回答" {
		t.Fatal("refresh must preserve answered state")
	}
}

func TestAddEvidenceRejectsDuplicateID(t *testing.T) {
	engine, _ := newTestEngine(10, time.Now())
	session := engine.NewSession("s1", "需求")
	if _, err := engine.AddEvidence(session, "ev-1", "a", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.AddEvidence(session, "ev-1", "b", ""); err == nil {
		t.Fatal("duplicate evidence ID should be rejected")
	}
}

func TestMockSuggesterMatchesKeywords(t *testing.T) {
	suggester := NewMockSuggester()

	all := suggester.Suggest("我们需要做一个登录功能", nil)
	if len(all) < 3 {
		t.Fatalf("login requirement should match several mocks, got %d", len(all))
	}

	followUps := suggester.Suggest("需要接入短信验证码", nil)
	found := false
	for _, item := range followUps {
		if item.ID == "fu-sms-channel" {
			found = true
		}
	}
	if !found {
		t.Fatal("SMS keyword should surface the SMS follow-up mock")
	}

	if items := suggester.Suggest("完全不相关的报表导出需求", nil); len(items) != 0 {
		t.Fatalf("unrelated requirement should match nothing, got %d", len(items))
	}
}
