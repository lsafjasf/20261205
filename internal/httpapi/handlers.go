package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"

	"retirementcalendar/internal/domain"
	"retirementcalendar/internal/service"
)

func (s *Server) listModels(w http.ResponseWriter, _ *http.Request) {
	state := s.service.State()
	models := append([]domain.Model(nil), state.Models...)
	sort.Slice(models, func(i, j int) bool {
		if models[i].RetirementDate == models[j].RetirementDate {
			return models[i].Name < models[j].Name
		}
		return models[i].RetirementDate < models[j].RetirementDate
	})
	writeJSON(w, http.StatusOK, models)
}

func (s *Server) createModel(w http.ResponseWriter, r *http.Request) {
	var model domain.Model
	if err := decodeJSON(w, r, &model); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.service.CreateModel(model)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateModel(w http.ResponseWriter, r *http.Request) {
	var patch service.ModelPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.service.UpdateModel(r.PathValue("id"), patch)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteModel(w http.ResponseWriter, r *http.Request) {
	removed, err := s.service.DeleteModel(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, removed)
}

func (s *Server) decommissionModel(w http.ResponseWriter, r *http.Request) {
	model, err := s.service.DecommissionModel(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, model)
}

func (s *Server) listDependencies(w http.ResponseWriter, _ *http.Request) {
	state := s.service.State()
	dependencies := append([]domain.Dependency(nil), state.Dependencies...)
	sort.Slice(dependencies, func(i, j int) bool {
		if dependencies[i].Kind == dependencies[j].Kind {
			return dependencies[i].Name < dependencies[j].Name
		}
		return dependencies[i].Kind < dependencies[j].Kind
	})
	writeJSON(w, http.StatusOK, dependencies)
}

func (s *Server) createDependency(w http.ResponseWriter, r *http.Request) {
	var dependency domain.Dependency
	if err := decodeJSON(w, r, &dependency); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.service.CreateDependency(dependency)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateDependency(w http.ResponseWriter, r *http.Request) {
	var patch service.DependencyPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.service.UpdateDependency(r.PathValue("id"), patch)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteDependency(w http.ResponseWriter, r *http.Request) {
	removed, err := s.service.DeleteDependency(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, removed)
}

func (s *Server) listBatches(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.service.State().Batches)
}

func (s *Server) createBatch(w http.ResponseWriter, r *http.Request) {
	var input service.BatchInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	batch, err := s.service.CreateBatch(input)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func (s *Server) startBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := s.service.StartBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) pauseBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := s.service.PauseBatch(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) resumeBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := s.service.ResumeBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) rollbackBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := s.service.RollbackBatch(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) verifyBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := s.service.VerifyBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) getGaps(w http.ResponseWriter, r *http.Request) {
	report, err := s.service.GapReport(r.Context(), r.URL.Query().Get("as_of"), r.URL.Query().Get("model_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) simulateGaps(w http.ResponseWriter, r *http.Request) {
	input := struct {
		AsOf    string `json:"as_of"`
		ModelID string `json:"model_id"`
	}{
		AsOf:    r.URL.Query().Get("as_of"),
		ModelID: r.URL.Query().Get("model_id"),
	}
	if r.Method == http.MethodPost && r.Body != nil {
		if err := decodeOptionalJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	report, err := s.service.SimulateGaps(r.Context(), input.AsOf, input.ModelID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) probeCapabilities(w http.ResponseWriter, r *http.Request) {
	input := struct {
		ModelID      string   `json:"model_id"`
		Model        string   `json:"model"`
		Capabilities []string `json:"capabilities"`
	}{
		ModelID:      r.URL.Query().Get("model_id"),
		Model:        r.URL.Query().Get("model"),
		Capabilities: capabilitiesFromQuery(r),
	}
	if r.Method == http.MethodPost && r.Body != nil {
		if err := decodeOptionalJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	modelID := input.ModelID
	if modelID == "" {
		modelID = input.Model
	}
	compatibility, err := s.service.Probe(r.Context(), modelID, input.Capabilities)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, compatibility)
}

func (s *Server) resolveRoute(w http.ResponseWriter, r *http.Request) {
	input := struct {
		DependencyID string `json:"dependency_id"`
		RequestID    string `json:"request_id"`
	}{
		DependencyID: r.URL.Query().Get("dependency_id"),
		RequestID:    r.URL.Query().Get("request_id"),
	}
	if r.Method == http.MethodPost && r.Body != nil {
		if err := decodeOptionalJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	decision, err := s.service.ResolveRoute(input.DependencyID, input.RequestID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, decision)
}

func (s *Server) listSnapshots(w http.ResponseWriter, _ *http.Request) {
	state := s.service.State()
	refs := make([]domain.SnapshotRef, 0, len(state.SnapshotIndex))
	for i := len(state.SnapshotIndex) - 1; i >= 0; i-- {
		refs = append(refs, state.SnapshotIndex[i])
	}
	writeJSON(w, http.StatusOK, refs)
}

func (s *Server) getSnapshot(w http.ResponseWriter, r *http.Request) {
	data, err := s.service.SnapshotByID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}

func capabilitiesFromQuery(r *http.Request) []string {
	var capabilities []string
	for _, value := range r.URL.Query()["capability"] {
		capabilities = append(capabilities, splitCapabilities(value)...)
	}
	for _, value := range r.URL.Query()["capabilities"] {
		capabilities = append(capabilities, splitCapabilities(value)...)
	}
	return domain.UniqueCapabilities(capabilities)
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(value)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) == nil {
		return errors.New("请求体只能包含一个 JSON 对象")
	}
	return nil
}
