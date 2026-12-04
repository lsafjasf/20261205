package main

import (
	"net/http"
	"strings"
	"time"
)

// handleViews /api/views 与 /api/views/{id}/...
// 派生视图只写视图文件，绝不触碰原始结果文件。
func (s *Server) handleViews(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/views")
	if rest == "" || rest == "/" {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		list, err := s.store.ListViews()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	v, err := s.store.GetView(parts[0])
	if err != nil {
		writeErr(w, err)
		return
	}
	if len(parts) == 1 {
		// 返回视图 + 应用筛选/标记后的条目（只读原始结果）
		res, err := s.store.GetResult(v.ResultID)
		if err != nil {
			writeErr(w, err)
			return
		}
		items, err := ApplyView(res, v)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"view":   v,
			"result": res,
			"items":  items,
		})
		return
	}
	switch parts[1] {
	case "filter": // 更新筛选，仅保存在视图文件
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var f Filter
		if err := decodeBody(r, &f); err != nil {
			writeErr(w, err)
			return
		}
		v.Filter = f
		v.UpdatedAt = time.Now()
		if err := s.store.SaveView(v); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	case "marks": // 设置/清除单条标记，仅保存在视图文件
		if len(parts) < 3 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		key := parts[2]
		switch r.Method {
		case http.MethodPut:
			var m Mark
			if err := decodeBody(r, &m); err != nil {
				writeErr(w, err)
				return
			}
			m.UpdatedAt = time.Now()
			v.Marks[key] = m
		case http.MethodDelete:
			delete(v.Marks, key)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		v.UpdatedAt = time.Now()
		if err := s.store.SaveView(v); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
