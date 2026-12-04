package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// AccessRequest is an application for an extended permission.
type AccessRequest struct {
	ID           string    `json:"id"`
	Tenant       string    `json:"tenant"`
	Role         string    `json:"role"`
	CapabilityID string    `json:"capabilityId"`
	DataLevel    string    `json:"dataLevel"`
	Reason       string    `json:"reason"`
	ImpactScope  []string  `json:"impactScope"`
	ExpiryPolicy string    `json:"expiryPolicy"`
	Status       string    `json:"status"` // pending | approved | rejected
	RequestedAt  time.Time `json:"requestedAt"`
	DecidedAt    time.Time `json:"decidedAt,omitempty"`
	DecidedBy    string    `json:"decidedBy,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitempty"`
	Revoked      bool      `json:"revoked"`
	RevokedAt    time.Time `json:"revokedAt,omitempty"`
}

// SessionGrant is the frozen snapshot of one capability a session holds.
type SessionGrant struct {
	CapabilityID string `json:"capabilityId"`
	DataLevel    string `json:"dataLevel"`
	Source       string `json:"source"` // baseline | request:<id>
}

// Session is an authorized AI session. Its grants are fixed at creation:
// later approvals never apply to it, but revocations take effect immediately.
type Session struct {
	ID        string         `json:"id"`
	Tenant    string         `json:"tenant"`
	Role      string         `json:"role"`
	CreatedAt time.Time      `json:"createdAt"`
	Grants    []SessionGrant `json:"grants"`
}

// AuditEntry records every decision, session authorization and revocation.
type AuditEntry struct {
	At      time.Time `json:"at"`
	Action  string    `json:"action"` // request | approve | reject | session.create | revoke
	Actor   string    `json:"actor"`
	Subject string    `json:"subject"`
	Detail  string    `json:"detail"`
}

type storeFile struct {
	Requests []AccessRequest `json:"requests"`
	Sessions []Session       `json:"sessions"`
	Audit    []AuditEntry    `json:"audit"`
	Seq      int             `json:"seq"`
}

// Store persists all mutable state to a single JSON file, synchronously.
type Store struct {
	mu   sync.Mutex
	path string
	data storeFile
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, s.flushLocked()
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("parse store %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) flushLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) nextIDLocked(prefix string) string {
	s.data.Seq++
	return fmt.Sprintf("%s-%06d", prefix, s.data.Seq)
}

func (s *Store) auditLocked(action, actor, subject, detail string) {
	s.data.Audit = append(s.data.Audit, AuditEntry{
		At: time.Now().UTC(), Action: action, Actor: actor, Subject: subject, Detail: detail,
	})
}
