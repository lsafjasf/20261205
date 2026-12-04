package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"crossdevicesync/internal/session"
	"crossdevicesync/internal/store"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var sess session.Session
	if err := json.NewDecoder(r.Body).Decode(&sess); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if sess.ID == "" {
		writeError(w, http.StatusBadRequest, errors.New("session id is required"))
		return
	}
	now := time.Now().UTC()
	sess.UpdatedAt = now
	if err := s.store.CreateSession(&sess); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	deviceID := r.Header.Get("X-Device-Id")
	if deviceID != "" {
		_ = s.store.RecordOperation(store.Operation{
			EntryID:   "create:" + deviceID + ":" + sess.ID,
			DeviceID:  deviceID,
			SessionID: sess.ID,
			Action:    "create_session",
			At:        now,
		})
		_ = s.store.MarkSync(deviceID, now)
	}
	created, _ := s.store.GetSession(sess.ID)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.store.GetSession(r.PathValue("id"))
	if err != nil {
		s.mapStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) mapStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeError(w, http.StatusInternalServerError, err)
}

func (s *Server) deviceState(w http.ResponseWriter, r *http.Request) {
	state, ok := s.store.DeviceState(r.PathValue("deviceId"))
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("unknown device"))
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) allDevices(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.store.AllDeviceStates()})
}
