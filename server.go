package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	store *Store
	model MockModel
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

func decodeBody(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// handleRunTool POST /api/tool/run {"type":"table|tree|log"}
func (s *Server) handleRunTool(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type ResultType `json:"type"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	res, err := RunTool(req.Type)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.store.SaveResult(res); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// handleResults /api/results 与 /api/results/{id}/...
func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/results")
	if rest == "" || rest == "/" {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		list, err := s.store.ListResults()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	res, err := s.store.GetResult(parts[0])
	if err != nil {
		writeErr(w, err)
		return
	}
	if len(parts) == 1 {
		writeJSON(w, http.StatusOK, res)
		return
	}
	switch parts[1] {
	case "raw": // 原始 JSON 下载
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+res.ID+`.json"`)
		_, _ = w.Write(res.Payload)
	case "interpret": // mock 模型解释
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		res.Interpretation = s.model.Interpret(res)
		if err := s.store.SaveResult(res); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	case "extend": // mock 新增回包，合并进结果
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if _, err := s.model.Extend(res); err != nil {
			writeErr(w, err)
			return
		}
		if err := s.store.SaveResult(res); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	case "views": // 基于该结果创建派生视图
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		_ = decodeBody(r, &req)
		if req.Name == "" {
			req.Name = "视图 " + time.Now().Format("15:04:05")
		}
		v := &DerivedView{
			ID:        newID("view"),
			ResultID:  res.ID,
			Name:      req.Name,
			Marks:     map[string]Mark{},
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		if err := s.store.SaveView(v); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, v)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
