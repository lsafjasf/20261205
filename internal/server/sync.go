package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"crossdevicesync/internal/session"
	"crossdevicesync/internal/store"
)

// SyncRequest is what a device uploads. Local is the device's edited
// session; BaseRevision is the revision it last synced from.
type SyncRequest struct {
	Local        *session.Session `json:"local"`
	BaseRevision int64            `json:"baseRevision"`
}

// SyncResponse returns the merged session and any conflicts the device must
// show on its conflict page.
type SyncResponse struct {
	Session      *session.Session   `json:"session"`
	Conflicts    []session.Conflict `json:"conflicts"`
	HasConflicts bool               `json:"hasConflicts"`
	SyncedAt     time.Time          `json:"syncedAt"`
}

func (s *Server) syncSession(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")
	deviceID := r.Header.Get("X-Device-Id")
	if deviceID == "" {
		writeError(w, http.StatusBadRequest, errors.New("X-Device-Id header is required"))
		return
	}

	var req SyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Local == nil || req.Local.ID != sessionID {
		writeError(w, http.StatusBadRequest, errors.New("local session id must match URL"))
		return
	}

	remote, err := s.store.GetSession(sessionID)
	if err != nil {
		s.mapStoreError(w, err)
		return
	}
	base, err := s.store.SnapshotAt(sessionID, req.BaseRevision)
	if err != nil {
		s.mapStoreError(w, err)
		return
	}

	now := time.Now().UTC()
	merged, newConflicts := session.Merge(session.MergeInput{
		Base:     base,
		Local:    req.Local,
		Remote:   remote,
		DeviceID: deviceID,
		Now:      now,
	})

	entryID := syncEntryID(deviceID, sessionID, req.BaseRevision, merged.Revision, newConflicts)
	if err := s.store.ApplyMerge(merged, newConflicts); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	_ = s.store.RecordOperation(store.Operation{
		EntryID:   entryID,
		DeviceID:  deviceID,
		SessionID: sessionID,
		Action:    "sync",
		Detail:    fmt.Sprintf("base=%d->rev=%d conflicts=%d", req.BaseRevision, merged.Revision, len(newConflicts)),
		At:        now,
	})
	_ = s.store.MarkSync(deviceID, now)

	allConflicts, _ := s.store.ListConflicts(sessionID)
	writeJSON(w, http.StatusOK, SyncResponse{
		Session:      merged,
		Conflicts:    allConflicts,
		HasConflicts: len(allConflicts) > 0,
		SyncedAt:     now,
	})
}

// syncEntryID makes the device-log entry idempotent for retries: the same
// device replaying the same base->revision transition with the same
// conflicts produces the same EntryID and is deduplicated.
func syncEntryID(deviceID, sessionID string, baseRev, newRev int64, conflicts []session.Conflict) string {
	h := sha256.New()
	h.Write([]byte(deviceID))
	h.Write([]byte{0})
	h.Write([]byte(sessionID))
	h.Write([]byte{0})
	fmt.Fprintf(h, "%d:%d", baseRev, newRev)
	for _, c := range conflicts {
		h.Write([]byte{0})
		h.Write([]byte(c.ID))
	}
	return "sync:" + hex.EncodeToString(h.Sum(nil)[:16])
}
