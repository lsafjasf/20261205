package web

import (
	"errors"
	"html/template"
	"net/http"

	"reviewqueue/internal/domain"
	"reviewqueue/internal/service"
)

// Handler 持有复核服务并渲染页面。
type Handler struct {
	svc  *service.Service
	repo *service.Repository
	tmpl *template.Template
}

func NewHandler(svc *service.Service, repo *service.Repository) (*Handler, error) {
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Handler{svc: svc, repo: repo, tmpl: tmpl}, nil
}

// Routes 注册全部路由。
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", h.handleQueue)
	mux.HandleFunc("GET /items/{itemID}", h.handleItem)
	mux.HandleFunc("POST /items/{itemID}/review", h.handleReview)
	mux.HandleFunc("GET /receipts/{receiptID}", h.handleReceipt)
	return mux
}

type queueView struct {
	Items []queueRow
}

type queueRow struct {
	Item          domain.QueueItem
	ReasonMessage string
	AnswerCount   int
}

func (h *Handler) handleQueue(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListQueue()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows := make([]queueRow, 0, len(items))
	for _, item := range items {
		row := queueRow{Item: item, AnswerCount: len(item.AnswerIDs)}
		if change, err := h.svc.FindChange(h.repo, item.ChangeID); err == nil {
			row.ReasonMessage = change.Reason.Message
		}
		rows = append(rows, row)
	}
	h.render(w, "queue.html", queueView{Items: rows})
}

type answerDetail struct {
	Answer     domain.HistoricalAnswer
	LatestNote string
}

type itemView struct {
	Item    domain.QueueItem
	Change  domain.ChangeEvent
	Answers []answerDetail
}

func (h *Handler) handleItem(w http.ResponseWriter, r *http.Request) {
	item, _, err := h.svc.GetItem(r.PathValue("itemID"))
	if err != nil {
		h.notFoundOrError(w, err)
		return
	}
	change, err := h.svc.FindChange(h.repo, item.ChangeID)
	if err != nil {
		h.notFoundOrError(w, err)
		return
	}
	answers := h.svc.FindAnswers(h.repo, item.AnswerIDs)
	details := make([]answerDetail, 0, len(answers))
	for _, answer := range answers {
		detail := answerDetail{Answer: answer}
		if record, err := h.svc.LoadAnswerConfirmation(answer.AnswerID); err == nil && record.Latest != nil {
			detail.LatestNote = record.Latest.Note
		}
		details = append(details, detail)
	}
	h.render(w, "item.html", itemView{Item: *item, Change: *change, Answers: details})
}

func (h *Handler) handleReview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	input := service.ReviewInput{
		ItemID:     r.PathValue("itemID"),
		Action:     r.PostFormValue("action"),
		ReviewedBy: r.PostFormValue("reviewed_by"),
		Note:       r.PostFormValue("note"),
	}
	if input.ReviewedBy == "" {
		input.ReviewedBy = "anonymous-reviewer"
	}

	receipt, err := h.svc.ProcessReview(h.repo, input)
	if err != nil {
		if errors.Is(err, service.ErrItemProcessed) || errors.Is(err, service.ErrInvalidAction) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if errors.Is(err, service.ErrItemNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/receipts/"+receipt.ReceiptID, http.StatusSeeOther)
}

type receiptView struct {
	Receipt       domain.Receipt
	Item          *domain.QueueItem
	Confirmations []confirmationRow
}

type confirmationRow struct {
	Confirmation domain.Confirmation
	ResultExists bool
}

func (h *Handler) handleReceipt(w http.ResponseWriter, r *http.Request) {
	receipt, err := h.svc.LoadReceipt(r.PathValue("receiptID"))
	if err != nil {
		h.notFoundOrError(w, err)
		return
	}
	item, _, err := h.svc.GetItem(receipt.ItemID)
	if err != nil {
		h.notFoundOrError(w, err)
		return
	}
	rows := make([]confirmationRow, 0, len(receipt.Confirmations))
	for _, confirmation := range receipt.Confirmations {
		rows = append(rows, confirmationRow{
			Confirmation: confirmation,
			ResultExists: confirmation.ResultFile != "",
		})
	}
	h.render(w, "receipt.html", receiptView{
		Receipt:       *receipt,
		Item:          item,
		Confirmations: rows,
	})
}

func (h *Handler) notFoundOrError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrItemNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func (h *Handler) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
