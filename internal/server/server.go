package server

import (
	"embed"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"clarifywizard/internal/store"
	"clarifywizard/internal/wizard"
)

//go:embed templates/*.html
var templateFS embed.FS

// Server 持有向导引擎、JSON 存储与渲染模板。
type Server struct {
	engine *wizard.Engine
	store  *store.FileStore
	tmpl   *template.Template
}

func New(engine *wizard.Engine, fileStore *store.FileStore) *Server {
	tmpl := template.Must(template.New("").ParseFS(templateFS, "templates/*.html"))
	return &Server{engine: engine, store: fileStore, tmpl: tmpl}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleWizard)
	mux.HandleFunc("POST /answer", s.handleAnswer)
	mux.HandleFunc("POST /skip", s.handleSkip)
	mux.HandleFunc("POST /evidence", s.handleEvidence)
	return mux
}

type wizardView struct {
	Session      *wizard.Session
	Batch        []*wizard.Question
	Answered     []*wizard.Question
	Skipped      []*wizard.Question
	Notice       string
	Error        string
	Remaining    int
	EvidenceNote string
}

func (s *Server) handleWizard(w http.ResponseWriter, r *http.Request) {
	session, err := s.store.Load()
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		session = s.engine.NewSession("demo-session", "我们需要做一个登录功能，支持账号密码登录并保证安全。")
		if err := s.store.Save(session); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	batch := s.engine.NextBatch(session)
	if err := s.store.Save(session); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	view := wizardView{
		Session:   session,
		Batch:     batch,
		Answered:  filterQuestions(session, wizard.StatusAnswered),
		Skipped:   filterQuestions(session, wizard.StatusSkipped),
		Remaining: countUnknown(session),
		Notice:    r.URL.Query().Get("notice"),
		Error:     r.URL.Query().Get("error"),
	}
	s.render(w, http.StatusOK, view)
}

func (s *Server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	session, err := s.store.Load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	questionID := r.FormValue("question_id")
	answer := r.FormValue("answer")
	if err := s.engine.Answer(session, questionID, answer); err != nil {
		log.Printf("answer failed: %v", err)
		http.Redirect(w, r, "/?error="+url.QueryEscape("回答不能为空，请填写后再提交"), http.StatusSeeOther)
		return
	}
	if err := s.store.Save(session); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?notice="+url.QueryEscape("已记录回答，该问题不会再次询问"), http.StatusSeeOther)
}

func (s *Server) handleSkip(w http.ResponseWriter, r *http.Request) {
	session, err := s.store.Load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	questionID := r.FormValue("question_id")
	reason := r.FormValue("reason")
	if err := s.engine.Skip(session, questionID, reason); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.store.Save(session); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?notice="+url.QueryEscape("已跳过并保留未知状态，新证据到达后可重新提问"), http.StatusSeeOther)
}

func (s *Server) handleEvidence(w http.ResponseWriter, r *http.Request) {
	session, err := s.store.Load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	content := r.FormValue("content")
	source := r.FormValue("source")
	if content == "" {
		http.Redirect(w, r, "/?error="+url.QueryEscape("证据内容不能为空"), http.StatusSeeOther)
		return
	}

	evidence, err := s.engine.AddEvidence(session, nextEvidenceID(session), content, source)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.store.Save(session); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("evidence %s persisted, %d questions in session", evidence.ID, len(session.Questions))
	http.Redirect(w, r, "/?notice="+url.QueryEscape("后续证据已写入 JSON，相关问题可能重新出现"), http.StatusSeeOther)
}

func (s *Server) render(w http.ResponseWriter, status int, view wizardView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, "wizard.html", view); err != nil {
		log.Printf("render template: %v", err)
	}
}

func filterQuestions(session *wizard.Session, status wizard.QuestionStatus) []*wizard.Question {
	var result []*wizard.Question
	for _, question := range session.Questions {
		if question.Status == status {
			result = append(result, question)
		}
	}
	return result
}

func countUnknown(session *wizard.Session) int {
	total := 0
	for _, question := range session.Questions {
		if question.Status != wizard.StatusAnswered {
			total++
		}
	}
	return total
}

func nextEvidenceID(session *wizard.Session) string {
	return "ev-" + strconv.Itoa(len(session.Evidence)+1)
}
