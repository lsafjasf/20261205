package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"modelpanel/internal/domain"
	"modelpanel/internal/mockllm"
)

type routeRequest = domain.ChatRequest

func (s *Server) handleRoute(w http.ResponseWriter, r *http.Request) {
	var req routeRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	rec, err := s.svc.Submit(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "路由或持久化失败: "+err.Error())
		return
	}
	writeJSON(w, rec.HTTPStatus, rec)
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if id := r.URL.Query().Get("id"); id != "" {
		s.writeRecord(w, id)
		return
	}
	records := s.svc.Store().Records(limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(records),
		"records": records,
	})
}

func (s *Server) handleRecordOne(w http.ResponseWriter, r *http.Request) {
	s.writeRecord(w, r.PathValue("id"))
}

func (s *Server) writeRecord(w http.ResponseWriter, id string) {
	rec, ok := s.svc.Store().GetRecord(id)
	if !ok {
		writeError(w, http.StatusNotFound, "找不到路由记录: "+id)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleConfigVersions(w http.ResponseWriter, r *http.Request) {
	versions := s.svc.Store().Versions()
	writeJSON(w, http.StatusOK, map[string]any{
		"count":    len(versions),
		"versions": versions,
	})
}

func (s *Server) handleBudget(w http.ResponseWriter, r *http.Request) {
	budget := s.svc.Store().BudgetSnapshot()
	cfg := s.svc.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"state":           budget,
		"policy":          cfg.Budget,
		"config_version":  cfg.Version,
		"config_checksum": s.svc.ConfigChecksum(),
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.svc.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"config":      cfg,
		"checksum":    s.svc.ConfigChecksum(),
		"config_path": s.svc.Manager().Path(),
		"presets":     []string{"v2-healthy"},
		"scenarios":   scenarioOptions(),
	})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	role := r.URL.Query().Get("role")
	if role == "" {
		role = r.Header.Get("X-User-Role")
	}
	if role == "" {
		role = domain.RoleUser
	}
	cfg := s.svc.Config()
	if _, ok := cfg.Roles[role]; !ok {
		writeError(w, http.StatusBadRequest, "未知角色: "+role)
		return
	}
	roleRank := domain.RoleRank(cfg, role)
	type modelView struct {
		domain.Model
		EligibleForRole bool     `json:"eligible_for_role"`
		BlockedReasons  []string `json:"blocked_reasons"`
	}
	views := make([]modelView, 0, len(cfg.Models))
	for _, m := range cfg.Models {
		v := modelView{Model: m, BlockedReasons: []string{}}
		if !m.Enabled {
			v.BlockedReasons = append(v.BlockedReasons, "模型已在配置中停用（R-ENABLED-01）")
		}
		if roleRank < domain.RoleRank(cfg, m.MinRole) {
			v.BlockedReasons = append(v.BlockedReasons, "角色 "+role+" 等级低于要求 "+m.MinRole+"（R-PERM-01）")
		}
		v.EligibleForRole = len(v.BlockedReasons) == 0
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"role":       role,
		"roles":      cfg.Roles,
		"role_order": cfg.RoleOrder,
		"models":     views,
		"note":       "候选模型仅可查看；force_model 越过权限/安全边界时服务端返回 403，不会调用被禁模型。",
	})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	cfg := s.svc.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"service":        "modelpanel",
		"runtime":        "Go 1.24 标准库 + 本地 mock",
		"config_version": cfg.Version,
		"roles":          cfg.Roles,
		"role_order":     cfg.RoleOrder,
		"scenarios":      scenarioOptions(),
		"endpoints": map[string]string{
			"route":           "POST /api/route",
			"records":         "GET /api/records",
			"record":          "GET /api/records/{id}",
			"models":          "GET /api/models?role=user",
			"config":          "GET /api/config",
			"config_update":   "PUT /api/config",
			"config_reload":   "POST /api/config/reload",
			"config_preset":   "POST /api/config/preset",
			"config_versions": "GET /api/config-versions",
			"budget":          "GET /api/budget",
		},
	})
}

func scenarioOptions() []map[string]string {
	return []map[string]string{
		{"id": "", "label": "跟随配置（含预置故障）"},
		{"id": mockllm.ScenarioHealthy, "label": "全部健康（忽略配置故障）"},
		{"id": mockllm.ScenarioPrimaryOutage, "label": "演练：主模型 503 过载"},
		{"id": mockllm.ScenarioPrimaryRateLimit, "label": "演练：主模型 429 限流"},
		{"id": mockllm.ScenarioAllDown, "label": "演练：所有候选故障"},
	}
}

type presetRequest struct {
	Preset  string `json:"preset"`
	Summary string `json:"summary"`
}

func (s *Server) handlePreset(w http.ResponseWriter, r *http.Request) {
	var req presetRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Preset == "" {
		req.Preset = "v2-healthy"
	}
	vr, err := s.svc.ApplyPreset(req.Preset, "api-preset", req.Summary)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version_record": vr, "checksum": s.svc.ConfigChecksum()})
}

func (s *Server) handleReloadConfig(w http.ResponseWriter, r *http.Request) {
	cfg, changed, err := s.svc.ReloadConfig()
	if err != nil {
		writeError(w, http.StatusBadRequest, "配置重载失败（保留上一份可用配置）: "+err.Error())
		return
	}
	if err := s.svc.EnsureCurrentVersion("file-reload", "手动重载配置文件"); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"changed":        changed,
		"config_version": cfg.Version,
		"checksum":       s.svc.ConfigChecksum(),
		"config":         cfg,
	})
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var cfg domain.Config
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeError(w, http.StatusBadRequest, "配置 JSON 解析失败: "+err.Error())
		return
	}
	vr, err := s.svc.UpdateConfig(cfg, "api", "")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version_record": vr, "checksum": s.svc.ConfigChecksum()})
}
