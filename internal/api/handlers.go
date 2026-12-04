package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

func (h *Handler) routes() {
	h.mux.HandleFunc("GET /api/v1/health", h.health)
	h.mux.HandleFunc("GET /api/v1/results/latest", h.latestResult)
	h.mux.HandleFunc("GET /api/v1/snapshots", h.listSnapshots)
	h.mux.HandleFunc("GET /api/v1/snapshots/{version}", h.getSnapshot)
	h.mux.HandleFunc("POST /api/v1/snapshots", h.createSnapshot)
	h.mux.HandleFunc("GET /api/v1/verify/{version}", h.verify)
	h.mux.HandleFunc("GET /api/v1/missing", h.missing)
	h.mux.HandleFunc("POST /api/v1/missing/fill", h.fillMissing)
	h.mux.HandleFunc("POST /api/v1/events", h.addEvent)
	h.mux.HandleFunc("POST /api/v1/costs", h.addCost)
	h.mux.HandleFunc("POST /api/v1/vouchers", h.addVoucher)
	h.mux.HandleFunc("GET /api/v1/vouchers", h.listVouchers)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) latestResult(w http.ResponseWriter, _ *http.Request) {
	result, err := h.svc.LatestResult()
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) listSnapshots(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.Manifest())
}

func (h *Handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
	version, err := parseVersion(r.PathValue("version"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	snap, err := h.svc.ReadSnapshot(version)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (h *Handler) createSnapshot(w http.ResponseWriter, r *http.Request) {
	trigger := "manual"
	if r.Body != nil && r.ContentLength != 0 {
		var body struct {
			Trigger string `json:"trigger"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if strings.TrimSpace(body.Trigger) != "" {
			trigger = body.Trigger
		}
	}
	snap, err := h.svc.CreateSnapshot(trigger)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	version, err := parseVersion(r.PathValue("version"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	report, _ := h.svc.Verify(version)
	status := http.StatusOK
	if !report.Verified {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, report)
}

func (h *Handler) missing(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"missing": h.svc.MissingCosts()})
}

func (h *Handler) fillMissing(w http.ResponseWriter, _ *http.Request) {
	report, err := h.svc.FillMissingCosts()
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) addEvent(w http.ResponseWriter, r *http.Request) {
	var event domain.UsageEvent
	if !decode(w, r, &event) {
		return
	}
	if err := h.svc.AddEvent(event); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, event)
}

func (h *Handler) addCost(w http.ResponseWriter, r *http.Request) {
	var cost domain.CostRecord
	if !decode(w, r, &cost) {
		return
	}
	report, err := h.svc.IngestCost(cost)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, report)
}

func (h *Handler) addVoucher(w http.ResponseWriter, r *http.Request) {
	var voucher domain.Voucher
	if !decode(w, r, &voucher) {
		return
	}
	if err := h.svc.AddVoucher(voucher); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, voucher)
}

func (h *Handler) listVouchers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"vouchers": h.svc.Vouchers()})
}

func parseVersion(raw string) (int, error) {
	version, err := strconv.Atoi(raw)
	if err != nil || version <= 0 {
		return 0, &badRequestError{message: "version must be a positive integer"}
	}
	return version, nil
}

type badRequestError struct{ message string }

func (e *badRequestError) Error() string { return e.message }
