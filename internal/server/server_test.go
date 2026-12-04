package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"clarifywizard/internal/store"
	"clarifywizard/internal/wizard"
)

func newTestServer(t *testing.T) (*Server, *store.FileStore) {
	t.Helper()
	fileStore := store.New(filepath.Join(t.TempDir(), "session.json"))
	engine := wizard.NewEngine(wizard.NewMockSuggester(), 3)
	srv := New(engine, fileStore)
	return srv, fileStore
}

func TestWizardSeedsSessionAndRendersQuestions(t *testing.T) {
	srv, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "交互式澄清向导") {
		t.Fatal("page title missing")
	}
	if !strings.Contains(body, "为什么影响答案") || !strings.Contains(body, "影响范围") {
		t.Fatal("question impact explanation missing")
	}
	if strings.Count(body, `name="question_id"`) < 2 {
		t.Fatalf("expected several rendered questions, body=%s", body)
	}
}

func TestAnswerThenSkipPersistAndDedupe(t *testing.T) {
	srv, fileStore := newTestServer(t)
	handler := srv.Routes()

	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/", nil))

	session, err := fileStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(session.Questions) < 2 {
		t.Fatalf("seeded questions = %d", len(session.Questions))
	}
	first := session.Questions[0].ID
	second := session.Questions[1].ID

	form := url.Values{"question_id": {first}, "answer": {"面向内部员工"}}
	answerRec := httptest.NewRecorder()
	handler.ServeHTTP(answerRec, formRequest(http.MethodPost, "/answer", form))
	if answerRec.Code != http.StatusSeeOther {
		t.Fatalf("answer status = %d", answerRec.Code)
	}

	skipForm := url.Values{"question_id": {second}, "reason": {"等待产品确认"}}
	skipRec := httptest.NewRecorder()
	handler.ServeHTTP(skipRec, formRequest(http.MethodPost, "/skip", skipForm))
	if skipRec.Code != http.StatusSeeOther {
		t.Fatalf("skip status = %d", skipRec.Code)
	}

	session, err = fileStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if session.FindQuestion(first).Status != wizard.StatusAnswered {
		t.Fatal("answer not persisted")
	}
	skipped := session.FindQuestion(second)
	if skipped.Status != wizard.StatusSkipped {
		t.Fatalf("skipped status = %s", skipped.Status)
	}
	if len(session.SkipRecords) != 1 || session.SkipRecords[0].Reason != "等待产品确认" {
		t.Fatalf("skip record missing: %+v", session.SkipRecords)
	}

	pageRec := httptest.NewRecorder()
	handler.ServeHTTP(pageRec, httptest.NewRequest(http.MethodGet, "/", nil))
	page := pageRec.Body.String()
	if strings.Contains(page, "value=\""+first+"\"") {
		t.Fatal("answered question must not be rendered again")
	}
	if !strings.Contains(page, "保持未知") {
		t.Fatal("skipped section should remain visible")
	}
}

func TestEvidenceFlowReasksSkippedQuestion(t *testing.T) {
	srv, fileStore := newTestServer(t)
	handler := srv.Routes()

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	session, _ := fileStore.Load()

	target := session.Questions[0].ID
	skipForm := url.Values{"question_id": {target}, "reason": {""}}
	handler.ServeHTTP(httptest.NewRecorder(), formRequest(http.MethodPost, "/skip", skipForm))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	evidenceForm := url.Values{"content": {"安全团队要求短信验证码并满足等保三级"}, "source": {"评审纪要"}}
	evidenceRec := httptest.NewRecorder()
	handler.ServeHTTP(evidenceRec, formRequest(http.MethodPost, "/evidence", evidenceForm))
	if evidenceRec.Code != http.StatusSeeOther {
		t.Fatalf("evidence status = %d", evidenceRec.Code)
	}

	session, err := fileStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(session.Evidence) != 1 {
		t.Fatalf("evidence not persisted: %+v", session.Evidence)
	}

	pageRec := httptest.NewRecorder()
	handler.ServeHTTP(pageRec, httptest.NewRequest(http.MethodGet, "/", nil))
	page := pageRec.Body.String()
	if !strings.Contains(page, "value=\""+target+"\"") {
		t.Fatal("skipped question should reappear once fresh evidence arrives")
	}
	if !strings.Contains(page, "等保") {
		t.Fatal("evidence-driven follow-up question missing from page")
	}
}

func TestEmptyAnswerAndEvidenceAreRejected(t *testing.T) {
	srv, fileStore := newTestServer(t)
	handler := srv.Routes()

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	session, _ := fileStore.Load()

	answerForm := url.Values{"question_id": {session.Questions[0].ID}, "answer": {"  "}}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, formRequest(http.MethodPost, "/answer", answerForm))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}

	evidenceForm := url.Values{"content": {""}, "source": {""}}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, formRequest(http.MethodPost, "/evidence", evidenceForm))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}

	session, _ = fileStore.Load()
	if len(session.Evidence) != 0 {
		t.Fatal("empty evidence must not be persisted")
	}
}

func formRequest(method, path string, form url.Values) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}
