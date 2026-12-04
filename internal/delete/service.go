// Package delete orchestrates field-scoped deletion requests: it
// validates every requested path against the deletion allowlist,
// applies only allowed fields through the store, writes the deletion
// ledger and records a permission event for the attempt.
package delete

import (
	"fmt"
	"strings"
	"time"

	"audit-export/internal/audit"
	"audit-export/internal/policy"
	"audit-export/internal/store"
)

// FieldsRejectedError lists requested fields that are not deletable.
type FieldsRejectedError struct {
	Rejected []string
}

func (e *FieldsRejectedError) Error() string {
	return "deletion rejected: fields not in allowlist: " + strings.Join(e.Rejected, ", ")
}

// Service wires the store and deletion policy.
type Service struct {
	Store  *store.Store
	Policy *policy.DeletionConfig
	Now    func() time.Time
}

// New builds a deletion service.
func New(st *store.Store, cfg *policy.DeletionConfig) *Service {
	if cfg == nil {
		cfg = policy.DefaultDeletionConfig()
	}
	return &Service{Store: st, Policy: cfg, Now: time.Now}
}

// Delete validates and applies a deletion request. A request containing
// any non-allowlisted field is rejected wholesale (no event is
// mutated) and the rejection is ledgered and audited as a permission
// event with status denied.
func (s *Service) Delete(req audit.DeletionRequest, actor policy.Principal) (audit.DeletionRecord, error) {
	now := s.now().UTC()
	if req.Target.Type != "event" && req.Target.Type != "chain" && req.Target.Type != "subject" {
		return audit.DeletionRecord{}, fmt.Errorf("deletion: invalid target type %q (want event|chain|subject)", req.Target.Type)
	}
	if strings.TrimSpace(req.Target.ID) == "" {
		return audit.DeletionRecord{}, fmt.Errorf("deletion: target id is required")
	}
	if req.RequestID == "" {
		req.RequestID = fmt.Sprintf("del-req-%d", now.UnixNano())
	}
	deletionID := fmt.Sprintf("del-%d", now.UnixNano())
	requested := normalizeFields(req.Fields)
	allowed, rejected := s.Policy.ValidateFields(requested)

	rec := audit.DeletionRecord{
		DeletionID:      deletionID,
		RequestID:       req.RequestID,
		CreatedAt:       now,
		Actor:           audit.ActorRef{ID: actor.ID, Role: actor.Role},
		Target:          req.Target,
		RequestedFields: requested,
		AllowedFields:   append([]string(nil), s.Policy.AllowedFields...),
		RejectedFields:  rejected,
		Reason:          req.Reason,
	}

	if len(rejected) > 0 || len(allowed) == 0 {
		rec.Status = "rejected"
		if len(rejected) > 0 {
			rec.Message = "one or more requested fields are not in the deletion allowlist; no fields were removed"
		} else {
			rec.Message = "no deletable fields requested"
		}
		if err := s.Store.RecordRejected(rec); err != nil {
			return rec, err
		}
		s.recordPermissionEvent(actor, req, "denied", rec.DeletionID, len(requested), rec.Message)
		return rec, &FieldsRejectedError{Rejected: rejected}
	}

	applied, err := s.Store.ApplyDeletion(rec)
	if err != nil {
		return rec, err
	}
	s.recordPermissionEvent(actor, req, "ok", applied.DeletionID, len(allowed),
		fmt.Sprintf("removed %d field path(s) across %d event(s)", len(applied.RemovedFields), applied.EventsAffected))
	return applied, nil
}

// recordPermissionEvent appends a kind=permission audit event so
// deletion attempts (including denials) are themselves part of the
// call-chain audit trail.
func (s *Service) recordPermissionEvent(actor policy.Principal, req audit.DeletionRequest, decision, deletionID string, fieldCount int, message string) {
	traceID := "trace-deletion-" + sanitize(req.RequestID)
	ev := audit.Event{
		EventID:   fmt.Sprintf("evt-perm-delete-%d", s.now().UnixNano()),
		TraceID:   traceID,
		Kind:      audit.KindPermission,
		Timestamp: s.now().UTC(),
		Actor:     audit.Actor{UserID: actor.ID, Role: actor.Role},
		Status:    map[bool]string{true: "denied", false: "ok"}[decision == "denied"],
		Payload: map[string]any{
			"action":      "audit:field_deletion",
			"decision":    decision,
			"deletion_id": deletionID,
			"target_type": req.Target.Type,
			"target_id":   req.Target.ID,
			"field_count": fieldCount,
			"reason":      req.Reason,
			"message":     message,
		},
	}
	if decision == "denied" {
		ev.Tags = []string{"anomaly", "permission-denied", "deletion-rejected"}
	}
	_, _ = s.Store.Append(ev)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func normalizeFields(fields []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func sanitize(s string) string {
	r := strings.NewReplacer(" ", "-", "/", "-", ":", "-", "_", "-")
	return r.Replace(s)
}
