package retention

import (
	"fmt"
	"time"
)

type Status string

const (
	StatusActive        Status = "active"
	StatusPendingDelete Status = "pending_delete"
	StatusPurgeDue      Status = "purge_due"
	StatusPurged        Status = "purged"
)

func (s Status) Valid() bool {
	return s == StatusActive || s == StatusPendingDelete || s == StatusPurgeDue || s == StatusPurged
}

type Window struct {
	Retention        Span      `json:"retention"`
	RetentionSeconds int64     `json:"retention_seconds"`
	RetentionSource  string    `json:"retention_source"`
	DeleteAt         time.Time `json:"delete_at"`
	Recovery         Span      `json:"recovery"`
	RecoverySeconds  int64     `json:"recovery_seconds"`
	RecoverySource   string    `json:"recovery_source"`
	RecoverableUntil time.Time `json:"recoverable_until"`
	PurgeAt          time.Time `json:"purge_at"`
}

type Schedule struct {
	Artifact             Artifact
	PolicyRevision       int
	Window               Window
	Status               Status
	Purged               bool
	PurgedAt             *time.Time
	PurgedPolicyRevision int
	PurgeReason          string
}

func (s Schedule) RecoveryWindow() RecoveryWindow {
	return RecoveryWindow{
		StartsAt:        s.Window.DeleteAt,
		EndsAt:          s.Window.RecoverableUntil,
		Duration:        s.Window.Recovery,
		DurationSeconds: s.Window.Recovery.Seconds(),
	}
}

type RecoveryWindow struct {
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	Duration        Span      `json:"duration"`
	DurationSeconds int64     `json:"duration_seconds"`
}

// ScheduleArtifact computes a delete time, soft-delete recovery window, and
// hard-purge time. A purge ledger entry always wins, even if the current policy
// would otherwise keep the artifact active.
func ScheduleArtifact(p Policy, artifact Artifact, now time.Time, purgeRecord *PurgeRecord) (Schedule, error) {
	rule, err := Resolve(p, artifact)
	if err != nil {
		return Schedule{}, err
	}
	deleteAt := artifact.CreatedAt.Add(rule.Retention.Duration())
	recoverableUntil := deleteAt.Add(rule.Recovery.Duration())
	schedule := Schedule{
		Artifact:       artifact,
		PolicyRevision: rule.PolicyRevision,
		Window: Window{
			Retention:        rule.Retention,
			RetentionSeconds: rule.Retention.Seconds(),
			RetentionSource:  rule.RetentionSource,
			DeleteAt:         deleteAt,
			Recovery:         rule.Recovery,
			RecoverySeconds:  rule.Recovery.Seconds(),
			RecoverySource:   rule.RecoverySource,
			RecoverableUntil: recoverableUntil,
			PurgeAt:          recoverableUntil,
		},
	}
	if purgeRecord != nil {
		at := purgeRecord.PurgedAt
		schedule.Status = StatusPurged
		schedule.Purged = true
		schedule.PurgedAt = &at
		schedule.PurgedPolicyRevision = purgeRecord.PolicyRevision
		schedule.PurgeReason = purgeRecord.Reason
		return schedule, nil
	}
	switch {
	case now.Before(deleteAt):
		schedule.Status = StatusActive
	case now.Before(recoverableUntil):
		schedule.Status = StatusPendingDelete
	default:
		schedule.Status = StatusPurgeDue
	}
	return schedule, nil
}

func ScheduleAll(state *State, policy Policy, now time.Time) ([]Schedule, error) {
	if state == nil {
		return nil, fmt.Errorf("state is required")
	}
	ledger := state.Ledger()
	schedules := make([]Schedule, 0, len(state.Artifacts))
	for _, artifact := range state.Artifacts {
		var record *PurgeRecord
		if purged, ok := ledger[artifact.ID]; ok {
			copy := purged
			record = &copy
		}
		schedule, err := ScheduleArtifact(policy, artifact, now, record)
		if err != nil {
			return nil, fmt.Errorf("schedule artifact %q: %w", artifact.ID, err)
		}
		schedules = append(schedules, schedule)
	}
	return schedules, nil
}
