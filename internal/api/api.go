package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"meetingnotes/internal/service"
	"meetingnotes/internal/store"
)

// Handler wires the proofreading API to the service layer.
type Handler struct {
	service *service.Service
}

func NewHandler(service *service.Service) http.Handler {
	handler := &Handler{service: service}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meetings/{id}", handler.getMeeting)
	mux.HandleFunc("POST /api/meetings/{id}/bootstrap", handler.bootstrap)
	mux.HandleFunc("GET /api/meetings/{id}/segments", handler.listSegments)
	mux.HandleFunc("GET /api/meetings/{id}/segments/{segmentID}", handler.getSegment)
	mux.HandleFunc("PUT /api/meetings/{id}/segments/{segmentID}/text", handler.editText)
	mux.HandleFunc("PUT /api/meetings/{id}/segments/{segmentID}/words/{wordIndex}", handler.confirmWord)
	mux.HandleFunc("PUT /api/meetings/{id}/segments/{segmentID}/speaker", handler.assignSpeaker)
	mux.HandleFunc("GET /api/meetings/{id}/summary", handler.getSummary)
	mux.HandleFunc("GET /api/meetings/{id}/recompute-log", handler.getRecomputeLog)
	mux.HandleFunc("GET /api/speakers", handler.listSpeakers)
	return mux
}

type envelope struct {
	Data  any       `json:"data,omitempty"`
	Error *apiError `json:"error,omitempty"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(envelope{Data: payload})
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(envelope{Error: &apiError{Code: code, Message: message}})
}

func decodeBody(writer http.ResponseWriter, request *http.Request, target any) bool {
	decoder := json.NewDecoder(request.Body)
	if err := decoder.Decode(target); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return false
	}
	return true
}

func mapServiceError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(writer, http.StatusNotFound, "meeting_not_found", err.Error())
	case strings.Contains(err.Error(), "segment not found"):
		writeError(writer, http.StatusNotFound, "segment_not_found", err.Error())
	case strings.Contains(err.Error(), "unknown speaker"):
		writeError(writer, http.StatusBadRequest, "unknown_speaker", err.Error())
	case strings.Contains(err.Error(), "out of range"):
		writeError(writer, http.StatusBadRequest, "word_index_out_of_range", err.Error())
	default:
		writeError(writer, http.StatusInternalServerError, "internal_error", err.Error())
	}
}

func (handler *Handler) getMeeting(writer http.ResponseWriter, request *http.Request) {
	meeting, err := handler.service.Get(request.PathValue("id"))
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, meeting)
}

type bootstrapRequest struct {
	Title string `json:"title"`
}

func (handler *Handler) bootstrap(writer http.ResponseWriter, request *http.Request) {
	var body bootstrapRequest
	if !decodeBody(writer, request, &body) {
		return
	}
	if body.Title == "" {
		body.Title = "本地 Mock 项目评审会"
	}
	meeting, err := handler.service.Bootstrap(request.PathValue("id"), body.Title)
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, meeting)
}

func (handler *Handler) listSegments(writer http.ResponseWriter, request *http.Request) {
	meeting, err := handler.service.Get(request.PathValue("id"))
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, meeting.Segments)
}

func (handler *Handler) getSegment(writer http.ResponseWriter, request *http.Request) {
	meeting, err := handler.service.Get(request.PathValue("id"))
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	for _, segment := range meeting.Segments {
		if segment.ID == request.PathValue("segmentID") {
			writeJSON(writer, http.StatusOK, segment)
			return
		}
	}
	writeError(writer, http.StatusNotFound, "segment_not_found", "segment not found")
}

type editTextRequest struct {
	Text string `json:"text"`
}

func (handler *Handler) editText(writer http.ResponseWriter, request *http.Request) {
	var body editTextRequest
	if !decodeBody(writer, request, &body) {
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeError(writer, http.StatusBadRequest, "empty_text", "text must not be empty")
		return
	}
	meeting, event, err := handler.service.EditSegment(
		request.PathValue("id"), request.PathValue("segmentID"), body.Text)
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"meeting": meeting, "recompute": event})
}

type confirmWordRequest struct {
	CorrectedText string `json:"corrected_text"`
}

func (handler *Handler) confirmWord(writer http.ResponseWriter, request *http.Request) {
	wordIndex, ok := parseIndex(writer, request.PathValue("wordIndex"))
	if !ok {
		return
	}
	var body confirmWordRequest
	if !decodeBody(writer, request, &body) {
		return
	}
	meeting, err := handler.service.ConfirmWord(
		request.PathValue("id"), request.PathValue("segmentID"), wordIndex, body.CorrectedText)
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, meeting)
}

type assignSpeakerRequest struct {
	SpeakerID string `json:"speaker_id"`
	Note      string `json:"note"`
}

func (handler *Handler) assignSpeaker(writer http.ResponseWriter, request *http.Request) {
	var body assignSpeakerRequest
	if !decodeBody(writer, request, &body) {
		return
	}
	if body.SpeakerID == "" {
		writeError(writer, http.StatusBadRequest, "missing_speaker", "speaker_id is required")
		return
	}
	meeting, err := handler.service.AssignSpeaker(
		request.PathValue("id"), request.PathValue("segmentID"), body.SpeakerID, body.Note)
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, meeting)
}

func (handler *Handler) getSummary(writer http.ResponseWriter, request *http.Request) {
	meeting, err := handler.service.Get(request.PathValue("id"))
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, meeting.Summary)
}

func (handler *Handler) getRecomputeLog(writer http.ResponseWriter, request *http.Request) {
	meeting, err := handler.service.Get(request.PathValue("id"))
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, meeting.RecomputeLog)
}

func (handler *Handler) listSpeakers(writer http.ResponseWriter, request *http.Request) {
	meeting, err := handler.service.ListSpeakers()
	if err != nil {
		mapServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, meeting)
}
