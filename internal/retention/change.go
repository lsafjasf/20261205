package retention

import (
	"fmt"
	"strings"
	"time"
)

type Direction string

const (
	DirectionEarlier      Direction = "earlier"
	DirectionLater        Direction = "later"
	DirectionSourceChange Direction = "source_changed"
)

type ArtifactChange struct {
	ID             string         `json:"id"`
	Label          string         `json:"label"`
	TenantID       string         `json:"tenant_id"`
	UserID         string         `json:"user_id"`
	FeatureID      string         `json:"feature_id"`
	Kind           Kind           `json:"kind"`
	Before         Window         `json:"before"`
	After          Window         `json:"after"`
	BeforeStatus   Status         `json:"before_status"`
	AfterStatus    Status         `json:"after_status"`
	RecoveryWindow RecoveryWindow `json:"recovery_window"`
	Direction      Direction      `json:"direction"`
}

type ImmutablePurge struct {
	ID                 string         `json:"id"`
	Label              string         `json:"label"`
	TenantID           string         `json:"tenant_id"`
	UserID             string         `json:"user_id"`
	FeatureID          string         `json:"feature_id"`
	Kind               Kind           `json:"kind"`
	PurgedAt           time.Time      `json:"purged_at"`
	PurgeReason        string         `json:"purge_reason"`
	Before             Window         `json:"before"`
	After              Window         `json:"after"`
	HypotheticalStatus Status         `json:"hypothetical_status"`
	RecoveryWindow     RecoveryWindow `json:"recovery_window"`
	Restored           bool           `json:"restored"`
	Note               string         `json:"note"`
}

type ChangeSummary struct {
	Affected         int `json:"affected"`
	Earlier          int `json:"earlier"`
	Later            int `json:"later"`
	SourceOnly       int `json:"source_only"`
	ImmutablePurged  int `json:"immutable_purged"`
	ImmutableChanges int `json:"immutable_changes"`
}

type ChangeReport struct {
	GeneratedAt time.Time        `json:"generated_at"`
	AsOf        time.Time        `json:"as_of"`
	OldRevision int              `json:"old_revision"`
	NewRevision int              `json:"new_revision"`
	Reason      string           `json:"reason"`
	Summary     ChangeSummary    `json:"summary"`
	Affected    []ArtifactChange `json:"affected"`
	Immutable   []ImmutablePurge `json:"immutable_purged"`
}

func ComparePolicies(state *State, oldPolicy, newPolicy Policy, now, generatedAt time.Time) (ChangeReport, error) {
	if state == nil {
		return ChangeReport{}, fmt.Errorf("state is required")
	}
	if err := oldPolicy.Validate(); err != nil {
		return ChangeReport{}, fmt.Errorf("old policy: %w", err)
	}
	if err := newPolicy.Validate(); err != nil {
		return ChangeReport{}, fmt.Errorf("new policy: %w", err)
	}
	oldSchedules, err := ScheduleAll(state, oldPolicy, now)
	if err != nil {
		return ChangeReport{}, err
	}
	newSchedules, err := ScheduleAll(state, newPolicy, now)
	if err != nil {
		return ChangeReport{}, err
	}
	oldByID := scheduleMap(oldSchedules)
	newByID := scheduleMap(newSchedules)
	ledger := state.Ledger()

	report := ChangeReport{
		GeneratedAt: generatedAt,
		AsOf:        now,
		OldRevision: oldPolicy.Revision,
		NewRevision: newPolicy.Revision,
		Reason:      newPolicy.Reason,
		Affected:    make([]ArtifactChange, 0),
		Immutable:   make([]ImmutablePurge, 0),
	}
	for _, artifact := range state.Artifacts {
		oldSchedule := oldByID[artifact.ID]
		newSchedule := newByID[artifact.ID]
		if _, purged := ledger[artifact.ID]; purged {
			report.Summary.ImmutablePurged++
			if windowsEqual(oldSchedule.Window, newSchedule.Window) {
				continue
			}
			hypothetical, scheduleErr := ScheduleArtifact(newPolicy, artifact, now, nil)
			if scheduleErr != nil {
				return ChangeReport{}, scheduleErr
			}
			report.Summary.ImmutableChanges++
			report.Immutable = append(report.Immutable, ImmutablePurge{
				ID:                 artifact.ID,
				Label:              artifact.Label,
				TenantID:           artifact.TenantID,
				UserID:             artifact.UserID,
				FeatureID:          artifact.FeatureID,
				Kind:               artifact.Kind,
				PurgedAt:           *oldSchedule.PurgedAt,
				PurgeReason:        oldSchedule.PurgeReason,
				Before:             oldSchedule.Window,
				After:              newSchedule.Window,
				HypotheticalStatus: hypothetical.Status,
				RecoveryWindow:     newSchedule.RecoveryWindow(),
				Restored:           false,
				Note:               "清除已执行；策略回滚不能恢复该对象",
			})
			continue
		}
		if windowsEqual(oldSchedule.Window, newSchedule.Window) {
			continue
		}
		direction := directionOf(oldSchedule.Window, newSchedule.Window)
		report.Summary.Affected++
		switch direction {
		case DirectionEarlier:
			report.Summary.Earlier++
		case DirectionLater:
			report.Summary.Later++
		default:
			report.Summary.SourceOnly++
		}
		report.Affected = append(report.Affected, ArtifactChange{
			ID:             artifact.ID,
			Label:          artifact.Label,
			TenantID:       artifact.TenantID,
			UserID:         artifact.UserID,
			FeatureID:      artifact.FeatureID,
			Kind:           artifact.Kind,
			Before:         oldSchedule.Window,
			After:          newSchedule.Window,
			BeforeStatus:   oldSchedule.Status,
			AfterStatus:    newSchedule.Status,
			RecoveryWindow: newSchedule.RecoveryWindow(),
			Direction:      direction,
		})
	}
	return report, nil
}

func ApplyPolicy(state *State, next Policy, now time.Time, reason string) (ChangeReport, error) {
	if state == nil {
		return ChangeReport{}, fmt.Errorf("state is required")
	}
	old := state.Policy.Clone()
	if next.Revision <= old.Revision {
		next.Revision = old.Revision + 1
	}
	next.UpdatedAt = now.UTC()
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		next.Reason = trimmed
	}
	if next.Reason == "" {
		next.Reason = "保留策略变更"
	}
	if err := next.Validate(); err != nil {
		return ChangeReport{}, err
	}
	report, err := ComparePolicies(state, old, next, now, now.UTC())
	if err != nil {
		return ChangeReport{}, err
	}
	history := make([]Policy, 0, len(state.PolicyHistory)+1)
	for _, historical := range state.PolicyHistory {
		if historical.Revision != old.Revision {
			history = append(history, historical)
		}
	}
	history = append(history, old)
	state.PolicyHistory = history
	state.Policy = next
	state.UpdatedAt = now.UTC()
	return report, nil
}

func RollbackPolicy(state *State, targetRevision int, now time.Time) (ChangeReport, error) {
	if targetRevision == state.Policy.Revision {
		return ChangeReport{}, fmt.Errorf("revision %d is already current", targetRevision)
	}
	target, ok := state.LookupRevision(targetRevision)
	if !ok {
		return ChangeReport{}, fmt.Errorf("revision %d not found", targetRevision)
	}
	next := target.Clone()
	next.Revision = state.Policy.Revision + 1
	next.UpdatedAt = now.UTC()
	next.Reason = fmt.Sprintf("回滚到修订 R%d", targetRevision)
	return ApplyPolicy(state, next, now, next.Reason)
}

func scheduleMap(schedules []Schedule) map[string]Schedule {
	result := make(map[string]Schedule, len(schedules))
	for _, schedule := range schedules {
		result[schedule.Artifact.ID] = schedule
	}
	return result
}

func windowsEqual(left, right Window) bool {
	return left.DeleteAt.Equal(right.DeleteAt) &&
		left.RecoverableUntil.Equal(right.RecoverableUntil) &&
		left.PurgeAt.Equal(right.PurgeAt) &&
		left.Retention == right.Retention &&
		left.Recovery == right.Recovery &&
		left.RetentionSource == right.RetentionSource &&
		left.RecoverySource == right.RecoverySource
}

func directionOf(before, after Window) Direction {
	switch {
	case after.PurgeAt.Before(before.PurgeAt):
		return DirectionEarlier
	case after.PurgeAt.After(before.PurgeAt):
		return DirectionLater
	default:
		return DirectionSourceChange
	}
}
