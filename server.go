package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

type Server struct {
	store *Store
	mock  *MockData
}

func NewServer(store *Store) *Server {
	mock, err := LoadMock("data/mock.json")
	if err != nil {
		panic("load mock catalog: " + err.Error())
	}
	return &Server{store: store, mock: mock}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/catalog", s.handleCatalog)
	mux.HandleFunc("GET /api/capabilities", s.handleCapabilities)
	mux.HandleFunc("GET /api/permissions", s.handlePermissions)
	mux.HandleFunc("POST /api/requests", s.handleCreateRequest)
	mux.HandleFunc("POST /api/requests/{id}/approve", s.handleApprove)
	mux.HandleFunc("POST /api/requests/{id}/reject", s.handleReject)
	mux.HandleFunc("POST /api/requests/{id}/revoke", s.handleRevoke)
	mux.HandleFunc("POST /api/sessions", s.handleCreateSession)
	mux.HandleFunc("GET /api/sessions", s.handleListSessions)
	mux.HandleFunc("GET /api/audit", s.handleAudit)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

// handleCatalog returns the full mock capability catalog including impact
// scope and expiry policy for each capability.
func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.mock.Capabilities)
}

// effectiveCapability is one entry on the review page.
type effectiveCapability struct {
	Capability
	Source    string `json:"source"` // baseline | request:<id>
	GrantedAt string `json:"grantedDataLevel"`
	Available bool   `json:"available"` // session data level covers it
}

// handleCapabilities lists capabilities available to a tenant+role at a
// given data level: mock baseline plus active approved extensions.
func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tenant, role, level := q.Get("tenant"), q.Get("role"), q.Get("dataLevel")
	if tenant == "" || role == "" || level == "" {
		writeErr(w, http.StatusBadRequest, "tenant, role and dataLevel are required")
		return
	}
	lvl, ok := dataLevelRank[level]
	if !ok {
		writeErr(w, http.StatusBadRequest, "unknown dataLevel "+level)
		return
	}
	var out []effectiveCapability
	add := func(capID, grantLevel, source string) {
		c := s.mock.capability(capID)
		if c == nil {
			return
		}
		out = append(out, effectiveCapability{
			Capability: *c,
			Source:     source,
			GrantedAt:  grantLevel,
			Available:  lvl >= dataLevelRank[c.MinDataLevel] && lvl <= dataLevelRank[grantLevel],
		})
	}
	for _, g := range s.mock.baselineFor(tenant, role) {
		add(g.CapabilityID, g.MaxDataLevel, "baseline")
	}
	snap := s.store.Snapshot()
	now := time.Now().UTC()
	for _, req := range snap.Requests {
		if req.Tenant == tenant && req.Role == role && req.Status == "approved" && !req.Revoked &&
			(req.ExpiresAt.IsZero() || now.Before(req.ExpiresAt)) {
			add(req.CapabilityID, req.DataLevel, "request:"+req.ID)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePermissions is the readable permission page data: baseline grants
// plus every request (any status) for the tenant+role.
func (s *Server) handlePermissions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tenant, role := q.Get("tenant"), q.Get("role")
	snap := s.store.Snapshot()
	resp := map[string]any{
		"tenant":   tenant,
		"role":     role,
		"baseline": s.mock.baselineFor(tenant, role),
		"requests": []AccessRequest{},
	}
	reqs := resp["requests"].([]AccessRequest)
	for _, req := range snap.Requests {
		if (tenant == "" || req.Tenant == tenant) && (role == "" || req.Role == role) {
			reqs = append(reqs, req)
		}
	}
	resp["requests"] = reqs
	writeJSON(w, http.StatusOK, resp)
}

type createRequestBody struct {
	Tenant       string `json:"tenant"`
	Role         string `json:"role"`
	CapabilityID string `json:"capabilityId"`
	DataLevel    string `json:"dataLevel"`
	Reason       string `json:"reason"`
}

// handleCreateRequest applies for an extended permission. The impact scope
// and expiry policy are attached from the local mock catalog.
func (s *Server) handleCreateRequest(w http.ResponseWriter, r *http.Request) {
	var body createRequestBody
	if !decode(w, r, &body) {
		return
	}
	c := s.mock.capability(body.CapabilityID)
	if c == nil {
		writeErr(w, http.StatusBadRequest, "unknown capability "+body.CapabilityID)
		return
	}
	if _, ok := dataLevelRank[body.DataLevel]; !ok {
		writeErr(w, http.StatusBadRequest, "unknown dataLevel "+body.DataLevel)
		return
	}
	req, err := s.store.AddRequest(AccessRequest{
		Tenant: body.Tenant, Role: body.Role,
		CapabilityID: body.CapabilityID, DataLevel: body.DataLevel,
		Reason:       body.Reason,
		ImpactScope:  c.ImpactScope,
		ExpiryPolicy: c.ExpiryPolicy,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

type decideBody struct {
	DecidedBy     string `json:"decidedBy"`
	ExpiresInDays int    `json:"expiresInDays"`
}

// handleApprove approves a pending request. The grant applies only to
// sessions created after the approval.
func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	var body decideBody
	if !decode(w, r, &body) {
		return
	}
	if body.DecidedBy == "" {
		body.DecidedBy = "reviewer"
	}
	if body.ExpiresInDays <= 0 {
		body.ExpiresInDays = 90
	}
	expiresAt := time.Now().UTC().Add(time.Duration(body.ExpiresInDays) * 24 * time.Hour)
	req, err := s.store.Decide(r.PathValue("id"), "approved", body.DecidedBy, expiresAt)
	s.respondDecision(w, req, err)
}

func (s *Server) handleReject(w http.ResponseWriter, r *http.Request) {
	var body decideBody
	if !decode(w, r, &body) {
		return
	}
	if body.DecidedBy == "" {
		body.DecidedBy = "reviewer"
	}
	req, err := s.store.Decide(r.PathValue("id"), "rejected", body.DecidedBy, time.Time{})
	s.respondDecision(w, req, err)
}

func (s *Server) respondDecision(w http.ResponseWriter, req AccessRequest, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeErr(w, http.StatusNotFound, "request not found")
	case err != nil:
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeJSON(w, http.StatusOK, req)
	}
}

type actorBody struct {
	Actor string `json:"actor"`
}

// handleRevoke disables an approved grant immediately, for every session,
// and keeps the audit record.
func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	var body actorBody
	if !decode(w, r, &body) {
		return
	}
	if body.Actor == "" {
		body.Actor = "reviewer"
	}
	req, err := s.store.Revoke(r.PathValue("id"), body.Actor)
	s.respondDecision(w, req, err)
}

type createSessionBody struct {
	Tenant string `json:"tenant"`
	Role   string `json:"role"`
}

// handleCreateSession authorizes a new session with a frozen snapshot of the
// grants effective right now.
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var body createSessionBody
	if !decode(w, r, &body) {
		return
	}
	if body.Tenant == "" || body.Role == "" {
		writeErr(w, http.StatusBadRequest, "tenant and role are required")
		return
	}
	sess, err := s.store.CreateSession(body.Tenant, body.Role, s.mock)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

// sessionView is a session with live revocation applied: revoked grants are
// flagged, never silently dropped.
type sessionView struct {
	Session
	Effective []sessionGrantView `json:"effective"`
}

type sessionGrantView struct {
	SessionGrant
	Revoked bool `json:"revoked"`
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	snap := s.store.Snapshot()
	revoked := map[string]bool{}
	for _, req := range snap.Requests {
		if req.Revoked {
			revoked["request:"+req.ID] = true
		}
	}
	out := []sessionView{}
	for _, sess := range snap.Sessions {
		v := sessionView{Session: sess}
		for _, g := range sess.Grants {
			v.Effective = append(v.Effective, sessionGrantView{g, revoked[g.Source]})
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Audit)
}
