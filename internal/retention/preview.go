package retention

import (
	"fmt"
	"sort"
	"time"
)

type Counts struct {
	Total         int   `json:"total"`
	Active        int   `json:"active"`
	PendingDelete int   `json:"pending_delete"`
	PurgeDue      int   `json:"purge_due"`
	Purged        int   `json:"purged"`
	Prompts       int   `json:"prompts"`
	Attachments   int   `json:"attachments"`
	Summaries     int   `json:"summaries"`
	Bytes         int64 `json:"bytes"`
}

func (c *Counts) Add(schedule Schedule) {
	c.Total++
	c.Bytes += schedule.Artifact.SizeBytes
	switch schedule.Status {
	case StatusActive:
		c.Active++
	case StatusPendingDelete:
		c.PendingDelete++
	case StatusPurgeDue:
		c.PurgeDue++
	case StatusPurged:
		c.Purged++
	}
	switch schedule.Artifact.Kind {
	case KindPrompt:
		c.Prompts++
	case KindAttachment:
		c.Attachments++
	case KindSummary:
		c.Summaries++
	}
}

type ArtifactView struct {
	ID                   string         `json:"id"`
	Label                string         `json:"label"`
	TenantID             string         `json:"tenant_id"`
	UserID               string         `json:"user_id"`
	FeatureID            string         `json:"feature_id"`
	Kind                 Kind           `json:"kind"`
	CreatedAt            time.Time      `json:"created_at"`
	SizeBytes            int64          `json:"size_bytes"`
	PolicyRevision       int            `json:"policy_revision"`
	Retention            Span           `json:"retention"`
	RetentionSeconds     int64          `json:"retention_seconds"`
	RetentionSource      string         `json:"retention_source"`
	DeleteAt             time.Time      `json:"delete_at"`
	Recovery             Span           `json:"recovery"`
	RecoverySeconds      int64          `json:"recovery_seconds"`
	RecoverySource       string         `json:"recovery_source"`
	RecoverableUntil     time.Time      `json:"recoverable_until"`
	PurgeAt              time.Time      `json:"purge_at"`
	RecoveryWindow       RecoveryWindow `json:"recovery_window"`
	Status               Status         `json:"status"`
	Purged               bool           `json:"purged"`
	PurgedAt             *time.Time     `json:"purged_at,omitempty"`
	PurgedPolicyRevision int            `json:"purged_policy_revision,omitempty"`
	PurgeReason          string         `json:"purge_reason,omitempty"`
}

func ViewOf(schedule Schedule) ArtifactView {
	return ArtifactView{
		ID:                   schedule.Artifact.ID,
		Label:                schedule.Artifact.Label,
		TenantID:             schedule.Artifact.TenantID,
		UserID:               schedule.Artifact.UserID,
		FeatureID:            schedule.Artifact.FeatureID,
		Kind:                 schedule.Artifact.Kind,
		CreatedAt:            schedule.Artifact.CreatedAt,
		SizeBytes:            schedule.Artifact.SizeBytes,
		PolicyRevision:       schedule.PolicyRevision,
		Retention:            schedule.Window.Retention,
		RetentionSeconds:     schedule.Window.RetentionSeconds,
		RetentionSource:      schedule.Window.RetentionSource,
		DeleteAt:             schedule.Window.DeleteAt,
		Recovery:             schedule.Window.Recovery,
		RecoverySeconds:      schedule.Window.RecoverySeconds,
		RecoverySource:       schedule.Window.RecoverySource,
		RecoverableUntil:     schedule.Window.RecoverableUntil,
		PurgeAt:              schedule.Window.PurgeAt,
		RecoveryWindow:       schedule.RecoveryWindow(),
		Status:               schedule.Status,
		Purged:               schedule.Purged,
		PurgedAt:             schedule.PurgedAt,
		PurgedPolicyRevision: schedule.PurgedPolicyRevision,
		PurgeReason:          schedule.PurgeReason,
	}
}

type GroupView struct {
	Key       string         `json:"key"`
	Counts    Counts         `json:"counts"`
	Artifacts []ArtifactView `json:"artifacts"`
}

type PreviewReport struct {
	GeneratedAt    time.Time      `json:"generated_at"`
	AsOf           time.Time      `json:"as_of"`
	PolicyRevision int            `json:"policy_revision"`
	Filter         Filter         `json:"filter,omitempty"`
	Summary        Counts         `json:"summary"`
	Tenants        []GroupView    `json:"tenants"`
	Users          []GroupView    `json:"users"`
	Features       []GroupView    `json:"features"`
	Artifacts      []ArtifactView `json:"artifacts"`
}

func BuildPreview(state *State, policy Policy, now, generatedAt time.Time, filter Filter) (PreviewReport, error) {
	if state == nil {
		return PreviewReport{}, fmt.Errorf("state is required")
	}
	schedules, err := ScheduleAll(state, policy, now)
	if err != nil {
		return PreviewReport{}, err
	}
	filtered := make([]Schedule, 0, len(schedules))
	for _, schedule := range schedules {
		if filter.Match(schedule.Artifact) {
			filtered = append(filtered, schedule)
		}
	}
	sortSchedules(filtered)

	report := PreviewReport{
		GeneratedAt:    generatedAt,
		AsOf:           now,
		PolicyRevision: policy.Revision,
		Filter:         filter,
	}
	tenantBuckets := map[string][]Schedule{}
	userBuckets := map[string][]Schedule{}
	featureBuckets := map[string][]Schedule{}
	views := make([]ArtifactView, 0, len(filtered))
	for _, schedule := range filtered {
		report.Summary.Add(schedule)
		views = append(views, ViewOf(schedule))
		tenantBuckets[schedule.Artifact.TenantID] = append(tenantBuckets[schedule.Artifact.TenantID], schedule)
		userBuckets[schedule.Artifact.UserID] = append(userBuckets[schedule.Artifact.UserID], schedule)
		featureBuckets[schedule.Artifact.FeatureID] = append(featureBuckets[schedule.Artifact.FeatureID], schedule)
	}
	report.Artifacts = views
	report.Tenants = buildGroups(tenantBuckets)
	report.Users = buildGroups(userBuckets)
	report.Features = buildGroups(featureBuckets)
	return report, nil
}

func buildGroups(buckets map[string][]Schedule) []GroupView {
	groups := make([]GroupView, 0, len(buckets))
	for _, key := range SortedKeys(buckets) {
		schedules := buckets[key]
		sortSchedules(schedules)
		group := GroupView{Key: key, Artifacts: make([]ArtifactView, 0, len(schedules))}
		for _, schedule := range schedules {
			group.Counts.Add(schedule)
			group.Artifacts = append(group.Artifacts, ViewOf(schedule))
		}
		groups = append(groups, group)
	}
	return groups
}

func sortSchedules(schedules []Schedule) {
	sort.SliceStable(schedules, func(i, j int) bool {
		left, right := schedules[i], schedules[j]
		if left.Window.DeleteAt.Equal(right.Window.DeleteAt) {
			if left.Artifact.Kind == right.Artifact.Kind {
				return left.Artifact.ID < right.Artifact.ID
			}
			return kindOrder(left.Artifact.Kind) < kindOrder(right.Artifact.Kind)
		}
		return left.Window.DeleteAt.Before(right.Window.DeleteAt)
	})
}

func kindOrder(kind Kind) int {
	switch kind {
	case KindPrompt:
		return 0
	case KindAttachment:
		return 1
	case KindSummary:
		return 2
	default:
		return 3
	}
}
