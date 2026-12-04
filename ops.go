package main

import (
	"errors"
	"fmt"
	"time"
)

var ErrNotFound = errors.New("not found")

// AddRequest registers a new access request as pending.
func (s *Store) AddRequest(req AccessRequest) (AccessRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req.ID = s.nextIDLocked("req")
	req.Status = "pending"
	req.RequestedAt = time.Now().UTC()
	s.data.Requests = append(s.data.Requests, req)
	s.auditLocked("request", req.Tenant+"/"+req.Role, req.ID,
		fmt.Sprintf("申请 %s @ %s", req.CapabilityID, req.DataLevel))
	return req, s.flushLocked()
}

// Decide approves or rejects a pending request. Approval only grants the
// capability to sessions created after this moment.
func (s *Store) Decide(id, decision, decidedBy string, expiresAt time.Time) (AccessRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Requests {
		r := &s.data.Requests[i]
		if r.ID != id {
			continue
		}
		if r.Status != "pending" {
			return *r, fmt.Errorf("request %s already %s", id, r.Status)
		}
		r.Status = decision
		r.DecidedAt = time.Now().UTC()
		r.DecidedBy = decidedBy
		if decision == "approved" {
			r.ExpiresAt = expiresAt
		}
		s.auditLocked(decisionToAction(decision), decidedBy, id,
			fmt.Sprintf("%s %s/%s 的 %s", decision, r.Tenant, r.Role, r.CapabilityID))
		return *r, s.flushLocked()
	}
	return AccessRequest{}, ErrNotFound
}

func decisionToAction(decision string) string {
	if decision == "approved" {
		return "approve"
	}
	return "reject"
}

// activeApproved returns approved, non-revoked, non-expired requests for a
// tenant+role at this moment.
func (s *Store) activeApprovedLocked(tenant, role string, now time.Time) []AccessRequest {
	var out []AccessRequest
	for _, r := range s.data.Requests {
		if r.Tenant != tenant || r.Role != role || r.Status != "approved" || r.Revoked {
			continue
		}
		if !r.ExpiresAt.IsZero() && now.After(r.ExpiresAt) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// CreateSession snapshots the tenant/role's currently effective grants.
// Approvals after this point do not flow into the session.
func (s *Store) CreateSession(tenant, role string, mock *MockData) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	sess := Session{
		ID:        s.nextIDLocked("sess"),
		Tenant:    tenant,
		Role:      role,
		CreatedAt: now,
	}
	for _, g := range mock.baselineFor(tenant, role) {
		sess.Grants = append(sess.Grants, SessionGrant{
			CapabilityID: g.CapabilityID, DataLevel: g.MaxDataLevel, Source: "baseline",
		})
	}
	for _, r := range s.activeApprovedLocked(tenant, role, now) {
		sess.Grants = append(sess.Grants, SessionGrant{
			CapabilityID: r.CapabilityID, DataLevel: r.DataLevel, Source: "request:" + r.ID,
		})
	}
	s.data.Sessions = append(s.data.Sessions, sess)
	s.auditLocked("session.create", tenant+"/"+role, sess.ID,
		fmt.Sprintf("新会话授权 %d 项能力", len(sess.Grants)))
	return sess, s.flushLocked()
}

// Revoke immediately disables an approved request for all sessions and keeps
// the audit trail.
func (s *Store) Revoke(requestID, actor string) (AccessRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Requests {
		r := &s.data.Requests[i]
		if r.ID != requestID {
			continue
		}
		if r.Status != "approved" {
			return *r, fmt.Errorf("request %s is %s, cannot revoke", requestID, r.Status)
		}
		if r.Revoked {
			return *r, fmt.Errorf("request %s already revoked", requestID)
		}
		r.Revoked = true
		r.RevokedAt = time.Now().UTC()
		s.auditLocked("revoke", actor, requestID,
			fmt.Sprintf("撤销 %s/%s 的 %s，立即生效", r.Tenant, r.Role, r.CapabilityID))
		return *r, s.flushLocked()
	}
	return AccessRequest{}, ErrNotFound
}

// IsRevoked reports whether a grant source (request:<id>) has been revoked.
func (s *Store) IsRevoked(source string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := source[len("request:"):]
	for _, r := range s.data.Requests {
		if r.ID == id {
			return r.Revoked
		}
	}
	return false
}

// Snapshot returns a consistent read-only view for the permission page.
func (s *Store) Snapshot() storeFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := storeFile{Seq: s.data.Seq}
	out.Requests = append(out.Requests, s.data.Requests...)
	out.Sessions = append(out.Sessions, s.data.Sessions...)
	out.Audit = append(out.Audit, s.data.Audit...)
	return out
}
