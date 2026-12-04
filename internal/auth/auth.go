// Package auth provides token-based identity and permission-scoped
// filtering for trajectory queries.
package auth

import "net/http"

// Role decides what a caller may see.
type Role string

const (
	RoleAdmin  Role = "admin"  // sees every trajectory and result
	RoleAuditor Role = "auditor" // sees every trajectory and result, read-only
	RoleViewer Role = "viewer" // sees only own trajectories
)

// Identity is the authenticated caller.
type Identity struct {
	Name string
	Role Role
}

// CanView reports whether the identity may view a trajectory/result
// owned by owner.
func (i Identity) CanView(owner string) bool {
	switch i.Role {
	case RoleAdmin, RoleAuditor:
		return true
	default:
		return i.Name == owner
	}
}

// CanScore reports whether the identity may trigger scoring.
func (i Identity) CanScore(owner string) bool {
	if i.Role == RoleAuditor {
		return false
	}
	return i.CanView(owner)
}

// Authenticator maps bearer tokens to identities.
type Authenticator struct {
	tokens map[string]Identity
}

// New builds an Authenticator from token->identity pairs.
func New(tokens map[string]Identity) *Authenticator { return &Authenticator{tokens: tokens} }

// FromRequest extracts the identity from X-Auth-Token.
func (a *Authenticator) FromRequest(r *http.Request) (Identity, bool) {
	id, ok := a.tokens[r.Header.Get("X-Auth-Token")]
	return id, ok
}
