package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"meetingnotes/internal/domain"
	"meetingnotes/internal/service"
	"meetingnotes/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	meetingService := service.New(store.New(t.TempDir()))
	if _, err := meetingService.Bootstrap("m1", "评审会"); err != nil {
		t.Fatal(err)
	}
	return NewHandler(meetingService), meetingService
}

func do(t *testing.T, handler http.Handler, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, target, reader)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeEnvelope(t *testing.T, response *httptest.ResponseRecorder) envelope {
	t.Helper()
	var envelope envelope
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response %q: %v", response.Body.String(), err)
	}
	return envelope
}

func TestProofreadingAPIFlow(t *testing.T) {
	handler, _ := newTestServer(t)

	response := do(t, handler, http.MethodGet, "/api/meetings/m1/segments", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("segments status = %d", response.Code)
	}
	envelope := decodeEnvelope(t, response)
	rawSegments, err := json.Marshal(envelope.Data)
	if err != nil {
		t.Fatal(err)
	}
	var segments []domain.Segment
	if err := json.Unmarshal(rawSegments, &segments); err != nil {
		t.Fatal(err)
	}
	if len(segments) != 5 {
		t.Fatalf("expected 5 segments, got %d", len(segments))
	}

	var conflictID string
	for _, segment := range segments {
		if segment.Attribution.Conflict {
			conflictID = segment.ID
		}
	}
	if conflictID == "" {
		t.Fatal("expected a conflict segment in mock data")
	}

	speakerResponse := do(t, handler, http.MethodPut,
		"/api/meetings/m1/segments/"+conflictID+"/speaker",
		map[string]string{"speaker_id": "S2", "note": "人工确认"})
	if speakerResponse.Code != http.StatusOK {
		t.Fatalf("assign speaker status = %d: %s", speakerResponse.Code, speakerResponse.Body.String())
	}

	editResponse := do(t, handler, http.MethodPut,
		"/api/meetings/m1/segments/SEG2/text",
		map[string]string{"text": "人工校对后的句子。"})
	if editResponse.Code != http.StatusOK {
		t.Fatalf("edit status = %d: %s", editResponse.Code, editResponse.Body.String())
	}

	logResponse := do(t, handler, http.MethodGet, "/api/meetings/m1/recompute-log", nil)
	if logResponse.Code != http.StatusOK {
		t.Fatalf("recompute log status = %d", logResponse.Code)
	}
	logEnvelope := decodeEnvelope(t, logResponse)
	rawLog, _ := json.Marshal(logEnvelope.Data)
	var events []domain.RecomputeEvent
	if err := json.Unmarshal(rawLog, &events); err != nil {
		t.Fatal(err)
	}
	if len(events) < 2 {
		t.Fatalf("expected recompute events for speaker and edit actions, got %d", len(events))
	}
}

func TestAPIRejectsUnknownMeetingAndEmptyEdit(t *testing.T) {
	handler, _ := newTestServer(t)

	missing := do(t, handler, http.MethodGet, "/api/meetings/nope", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown meeting, got %d", missing.Code)
	}
	empty := do(t, handler, http.MethodPut, "/api/meetings/m1/segments/SEG2/text",
		map[string]string{"text": "  "})
	if empty.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty text, got %d", empty.Code)
	}
	invalidWord := do(t, handler, http.MethodPut, "/api/meetings/m1/segments/SEG2/words/abc",
		map[string]string{})
	if invalidWord.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid word index, got %d", invalidWord.Code)
	}
	outOfRange := do(t, handler, http.MethodPut, "/api/meetings/m1/segments/SEG2/words/999",
		map[string]string{})
	if outOfRange.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range word index, got %d", outOfRange.Code)
	}
}
