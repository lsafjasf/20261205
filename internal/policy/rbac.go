// Package policy implements the tiny role-based access control used by
// the audit HTTP service and the field-level deletion allowlist.
// It is stdlib-only and driven by configs/rbac.json.
package policy

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Permission names.
const (
	PermView   = "audit:view"
	PermIngest = "audit:ingest"
	PermExport = "audit:export"
	PermDelete = "audit:delete"
	PermConfig = "audit:config"
)

// RoleConfig lists the permissions granted to one role.
type RoleConfig struct {
	Permissions []string `json:"permissions"`
}

// RBACConfig is the rbac.json file shape.
type RBACConfig struct {
	PolicyVersion string                `json:"policy_version"`
	Description   string                `json:"description"`
	Roles         map[string]RoleConfig `json:"roles"`
	Tokens        map[string]string     `json:"tokens"`
}

// Principal is the resolved caller identity and its permission set.
type Principal struct {
	ID         string
	Role       string
	AuthMethod string // bearer-token | x-audit-role | anonymous
	perms      map[string]bool
}

// Can reports whether the principal holds permission.
func (p Principal) Can(permission string) bool {
	if p.perms == nil {
		return false
	}
	return p.perms[permission]
}

// Authenticated reports whether any credential was presented.
func (p Principal) Authenticated() bool { return p.AuthMethod != "anonymous" }

// RBAC resolves credentials against the loaded config.
type RBAC struct {
	cfg *RBACConfig
}

// DefaultRBACConfig mirrors configs/rbac.json.
func DefaultRBACConfig() *RBACConfig {
	return &RBACConfig{
		PolicyVersion: "1.0",
		Roles: map[string]RoleConfig{
			"viewer":  {Permissions: []string{PermView}},
			"auditor": {Permissions: []string{PermView, PermIngest, PermExport}},
			"admin":   {Permissions: []string{PermView, PermIngest, PermExport, PermDelete, PermConfig}},
		},
		Tokens: map[string]string{
			"demo-token-viewer":  "viewer",
			"demo-token-auditor": "auditor",
			"demo-token-admin":   "admin",
		},
	}
}

// LoadRBACConfig reads an rbac.json file.
func LoadRBACConfig(path string) (*RBACConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read rbac config %s: %w", path, err)
	}
	cfg := DefaultRBACConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse rbac config %s: %w", path, err)
	}
	if len(cfg.Roles) == 0 {
		cfg = DefaultRBACConfig()
	}
	return cfg, nil
}

// NewRBAC builds an RBAC resolver. A nil config uses defaults.
func NewRBAC(cfg *RBACConfig) *RBAC {
	if cfg == nil {
		cfg = DefaultRBACConfig()
	}
	return &RBAC{cfg: cfg}
}

// Config exposes the underlying config (for diagnostics/tests).
func (r *RBAC) Config() *RBACConfig { return r.cfg }

// ResolveFromHeaders resolves a principal from Authorization bearer
// token first, then the X-Audit-Role dev header. Unknown credentials
// yield an anonymous principal (no permissions).
func (r *RBAC) ResolveFromHeaders(authorization, roleHeader string) Principal {
	if token := bearerToken(authorization); token != "" {
		if role, ok := r.cfg.Tokens[token]; ok {
			return r.principalFor(role, "bearer-token", "token:"+role)
		}
		return Principal{ID: "unknown-token", Role: "unknown", AuthMethod: "bearer-token"}
	}
	if roleHeader = strings.TrimSpace(roleHeader); roleHeader != "" {
		return r.principalFor(strings.ToLower(roleHeader), "x-audit-role", "header:"+strings.ToLower(roleHeader))
	}
	return Principal{ID: "anonymous", Role: "anonymous", AuthMethod: "anonymous"}
}

func (r *RBAC) principalFor(role, method, id string) Principal {
	rc, ok := r.cfg.Roles[role]
	if !ok {
		return Principal{ID: id, Role: role, AuthMethod: method}
	}
	perms := make(map[string]bool, len(rc.Permissions))
	for _, p := range rc.Permissions {
		perms[p] = true
	}
	return Principal{ID: id, Role: role, AuthMethod: method, perms: perms}
}

func bearerToken(header string) string {
	parts := strings.SplitN(header, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}
