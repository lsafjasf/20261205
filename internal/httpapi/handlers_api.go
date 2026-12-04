package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"audit-export/internal/audit"
	"audit-export/internal/chain"
	"audit-export/internal/delete"
	"audit-export/internal/export"
	"audit-export/internal/store"
)

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	traceID := query.Get("trace_id")
	kind := audit.Kind(query.Get("kind"))
	if kind != "" && !kind.Valid() {
		writeAPIError(w, http.StatusBadRequest, "invalid_kind", "kind must be one of model|retrieval|tool|permission")
		return
	}
	limit := 200
	if raw := query.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 1000 {
		limit = 1000
	}
	events := s.Store.Filter(traceID, kind, limit)
	masked := s.Masker.MaskEvents(events)
	writeJSON(w, http.StatusOK, map[string]any{
		"count":  len(masked),
		"events": masked,
		"role":   principalFrom(r.Context()).Role,
	})
}

type ingestBody struct {
	Event  *audit.Event  `json:"event"`
	Events []audit.Event `json:"events"`
}

func (s *Server) ingestEvents(w http.ResponseWriter, r *http.Request) {
	var body ingestBody
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	incoming := make([]audit.Event, 0, len(body.Events)+1)
	if body.Event != nil {
		incoming = append(incoming, *body.Event)
	}
	incoming = append(incoming, body.Events...)
	if len(incoming) == 0 {
		writeAPIError(w, http.StatusBadRequest, "empty_batch", "provide event or events[]")
		return
	}
	batchTrace := "trace-ingest-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	saved := make([]audit.Event, 0, len(incoming))
	for i, ev := range incoming {
		if !ev.Kind.Valid() {
			writeAPIError(w, http.StatusBadRequest, "invalid_kind",
				"event #"+strconv.Itoa(i)+" kind must be model|retrieval|tool|permission")
			return
		}
		if ev.TraceID == "" {
			ev.TraceID = batchTrace
		}
		if ev.EventID == "" {
			ev.EventID = "evt-ingest-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "-" + strconv.Itoa(i)
		}
		stored, err := s.Store.Append(ev)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "append_failed", err.Error())
			return
		}
		saved = append(saved, stored)
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"created": len(saved),
		"events":  s.Masker.MaskEvents(saved),
	})
}

func (s *Server) chainReports(ctx context.Context) []audit.ChainSummary {
	events := s.Store.List()
	masked := s.Masker.MaskEvents(events)
	samples, _ := s.Exporter.AnomalySamples(ctx)
	return chain.Aggregate(masked, samples)
}

func (s *Server) listChains(w http.ResponseWriter, r *http.Request) {
	chains := s.chainReports(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": time.Now().UTC(),
		"chain_count":  len(chains),
		"chains":       chains,
	})
}

func (s *Server) getChain(w http.ResponseWriter, r *http.Request) {
	traceID := r.PathValue("traceID")
	events := s.Store.Filter(traceID, "", 0)
	if len(events) == 0 {
		writeAPIError(w, http.StatusNotFound, "chain_not_found", "no events for trace_id "+traceID)
		return
	}
	masked := s.Masker.MaskEvents(events)
	samples, _ := s.Exporter.AnomalySamples(r.Context())
	chains := chain.Aggregate(masked, samples)
	writeJSON(w, http.StatusOK, chains[0])
}

func (s *Server) listAnomalies(w http.ResponseWriter, r *http.Request) {
	chains := s.chainReports(r.Context())
	anomalous := make([]audit.ChainSummary, 0)
	for _, ch := range chains {
		if ch.HasAnomaly {
			anomalous = append(anomalous, ch)
		}
	}
	samples, _ := s.Exporter.AnomalySamples(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"source":           "local-mock",
		"samples":          samples,
		"anomalous_chains": anomalous,
		"anomalous_count":  len(anomalous),
	})
}

func (s *Server) createExport(w http.ResponseWriter, r *http.Request) {
	var req export.CreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	req.Actor = audit.ActorRef{ID: principalFrom(r.Context()).ID, Role: principalFrom(r.Context()).Role}
	receipt, _, err := s.Exporter.Create(r.Context(), req)
	if err != nil {
		writeExportError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"receipt": receipt})
}

func writeExportError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, export.ErrBaseNotFound):
		writeAPIError(w, http.StatusNotFound, "base_export_not_found", err.Error())
	case errors.Is(err, export.ErrNoBase):
		writeAPIError(w, http.StatusConflict, "no_base_version", err.Error())
	case strings.Contains(err.Error(), "unknown mode"):
		writeAPIError(w, http.StatusBadRequest, "invalid_mode", err.Error())
	default:
		writeAPIError(w, http.StatusInternalServerError, "export_failed", err.Error())
	}
}

func (s *Server) listExports(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"exports": s.Exporter.Ledger.List()})
}

func (s *Server) getReceipt(w http.ResponseWriter, r *http.Request) {
	exportID := r.PathValue("exportID")
	receipt, ok := s.Exporter.Ledger.Get(exportID)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "receipt_not_found", "no export receipt for "+exportID)
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}

func (s *Server) getBundle(w http.ResponseWriter, r *http.Request) {
	exportID := r.PathValue("exportID")
	bundle, err := s.Exporter.LoadBundle(exportID)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "bundle_not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, bundle)
}

func (s *Server) createDeletion(w http.ResponseWriter, r *http.Request) {
	var req audit.DeletionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	principal := principalFrom(r.Context())
	record, err := s.Deleter.Delete(req, principal)
	if err != nil {
		var rejected *delete.FieldsRejectedError
		if errors.As(err, &rejected) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "fields_rejected", "message": err.Error(),
				"rejected_fields": rejected.Rejected, "record": record,
			})
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			writeAPIError(w, http.StatusNotFound, "target_not_found", err.Error())
			return
		}
		writeAPIError(w, http.StatusBadRequest, "deletion_invalid", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"record": record})
}

func (s *Server) listDeletions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"deletions": s.Store.Deletions()})
}
