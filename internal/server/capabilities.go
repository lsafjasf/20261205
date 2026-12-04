package server

import (
	"net/http"

	"multimodal-upload/internal/model"
	"multimodal-upload/internal/rbac"
)

// roleFromRequest resolves the caller role from header or query param.
func roleFromRequest(policy *rbac.Policy, r *http.Request) rbac.Role {
	name := r.Header.Get("X-Role")
	if name == "" {
		name = r.URL.Query().Get("role")
	}
	role, _ := policy.Resolve(name)
	return role
}

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	role := roleFromRequest(s.policy, r)
	kindLimits := map[string]any{}
	for kind, kindCfg := range s.cfg.Kinds {
		kindLimits[string(kind)] = map[string]any{
			"maxSize":     kindCfg.MaxSize,
			"maxAttempts": kindCfg.MaxAttempts,
			"queue":       string(kind) + "-queue",
			"allowed":     role.Allowed[kind],
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"role":         role.Name,
		"label":        role.Label,
		"maxBatch":     role.MaxBatch,
		"canRetry":     role.CanRetry,
		"canListAll":   role.CanListAll,
		"allowedKinds": allowedKinds(role),
		"kindLimits":   kindLimits,
		"maxBodyBytes": s.cfg.MaxBodyBytes,
	})
}

func allowedKinds(role rbac.Role) []string {
	all := []model.MediaKind{model.KindImage, model.KindAudio, model.KindDocument}
	out := []string{}
	for _, kind := range all {
		if role.Allowed[kind] {
			out = append(out, string(kind))
		}
	}
	return out
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "资源不存在")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexHTML)
}
