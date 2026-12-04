package retention

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func Handler(service *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/archive", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /archive", handleArchivePage(service, false))
	mux.HandleFunc("GET /archive/{id}", handleArchivePage(service, true))

	mux.HandleFunc("GET /api/policy", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, service.Policy())
	})
	mux.HandleFunc("PUT /api/policy", func(w http.ResponseWriter, r *http.Request) {
		var patch PolicyPatch
		if err := decodeJSON(w, r, &patch, true); err != nil {
			writeAPIError(w, err)
			return
		}
		policy, err := service.UpdatePolicy(patch, actorFrom(r))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, policy)
	})

	mux.HandleFunc("GET /api/records", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"records": service.Records()})
	})
	mux.HandleFunc("POST /api/records", func(w http.ResponseWriter, r *http.Request) {
		var request CreateRecordRequest
		if err := decodeJSON(w, r, &request, true); err != nil {
			writeAPIError(w, err)
			return
		}
		record, err := service.CreateRecord(request, actorFrom(r))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, record)
	})
	mux.HandleFunc("GET /api/records/{id}", func(w http.ResponseWriter, r *http.Request) {
		record, err := service.Record(r.PathValue("id"))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, record)
	})

	mux.HandleFunc("GET /api/archive", func(w http.ResponseWriter, _ *http.Request) {
		entries, err := service.Archive("api")
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
	})
	mux.HandleFunc("GET /api/archive/{id}", func(w http.ResponseWriter, r *http.Request) {
		entry, err := service.ArchiveEntry(r.PathValue("id"), "api")
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /api/cleanup", func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			if err := decodeOptionalJSON(w, r, &struct{}{}); err != nil {
				writeAPIError(w, err)
				return
			}
		}
		result, err := service.Cleanup(actorFrom(r))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("GET /api/cleanup/batches", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"batches": service.Batches()})
	})

	mux.HandleFunc("GET /api/holds", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"holds": service.Holds()})
	})
	mux.HandleFunc("POST /api/holds", func(w http.ResponseWriter, r *http.Request) {
		var request CreateHoldRequest
		if err := decodeJSON(w, r, &request, true); err != nil {
			writeAPIError(w, err)
			return
		}
		hold, err := service.PlaceHold(request, actorFrom(r))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, hold)
	})
	mux.HandleFunc("POST /api/holds/{id}/release", func(w http.ResponseWriter, r *http.Request) {
		var request ReleaseHoldRequest
		if err := decodeJSON(w, r, &request, false); err != nil {
			writeAPIError(w, err)
			return
		}
		hold, err := service.ReleaseHold(r.PathValue("id"), request, actorFrom(r))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, hold)
	})
	mux.HandleFunc("DELETE /api/holds/{id}", func(w http.ResponseWriter, r *http.Request) {
		hold, err := service.ReleaseHold(r.PathValue("id"), ReleaseHoldRequest{}, actorFrom(r))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, hold)
	})

	mux.HandleFunc("GET /api/audit", func(w http.ResponseWriter, r *http.Request) {
		limit := 100
		if raw := r.URL.Query().Get("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > 1000 {
				writeAPIError(w, invalidError("limit must be between 1 and 1000"))
				return
			}
			limit = parsed
		}
		events, err := service.AuditEvents(limit)
		if err != nil {
			writeAPIError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
	})
	return securityHeaders(mux)
}

func actorFrom(r *http.Request) string {
	actor := strings.TrimSpace(r.Header.Get("X-Actor"))
	if actor == "" {
		return "api"
	}
	if len(actor) > 128 {
		return actor[:128]
	}
	return actor
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any, required bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		if errors.Is(err, io.EOF) && !required {
			return nil
		}
		return invalidError("invalid JSON request body: " + err.Error())
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return invalidError("request body must contain a single JSON object")
	}
	return nil
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	if r.Body == nil {
		return nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(destination); err != nil && !errors.Is(err, io.EOF) {
		return invalidError("invalid JSON request body: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		_, _ = fmt.Fprintln(w, `{"error":"failed to encode response"}`)
	}
}

func writeAPIError(w http.ResponseWriter, err error) {
	code, isDomain := errorCode(err)
	status := http.StatusInternalServerError
	if isDomain {
		switch code {
		case CodeInvalidArgument:
			status = http.StatusBadRequest
		case CodeNotFound:
			status = http.StatusNotFound
		case CodeConflict, CodeAlreadyPurged:
			status = http.StatusConflict
		}
	}
	if status == http.StatusInternalServerError {
		err = errors.New("internal retention service error")
		code = "internal_error"
	}
	writeJSON(w, status, map[string]string{
		"error": err.Error(),
		"code":  string(code),
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
