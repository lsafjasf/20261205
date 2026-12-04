package server

import (
	"errors"
	"net/http"

	"multimodal-upload/internal/queue"
)

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	role := roleFromRequest(s.policy, r)
	if batchID := r.URL.Query().Get("batchId"); batchID != "" {
		items := s.state.ListBatch(batchID)
		if !role.CanListAll && len(items) > 0 && items[0].Role != role.Name {
			writeError(w, http.StatusForbidden, "PERMISSION_DENIED",
				"无权查看其他角色的批次")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"batchId": batchID, "items": items})
		return
	}

	if !role.CanListAll {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED",
			"角色 "+role.Name+" 只能按批次查询")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.state.List()})
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	role := roleFromRequest(s.policy, r)
	id := r.PathValue("id")
	att, ok := s.state.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "附件不存在")
		return
	}
	if !role.CanListAll && att.Role != role.Name {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED", "无权查看该附件")
		return
	}
	writeJSON(w, http.StatusOK, att)
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	role := roleFromRequest(s.policy, r)
	if !role.CanRetry {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED",
			"角色 "+role.Name+" 无重试权限")
		return
	}
	id := r.PathValue("id")
	if att, ok := s.state.Get(id); ok && !role.CanListAll && att.Role != role.Name {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED", "无权重试该附件")
		return
	}

	att, err := s.queues.Retry(id)
	if err != nil {
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, queue.ErrNotFound):
			status = http.StatusNotFound
		case errors.Is(err, queue.ErrBusy), errors.Is(err, queue.ErrAlreadyDone):
			status = http.StatusConflict
		}
		writeError(w, status, "RETRY_REJECTED", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"message":    "已重新进入 " + att.Queue,
		"attachment": att,
	})
}
