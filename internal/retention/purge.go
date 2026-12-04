package retention

import (
	"fmt"
	"sort"
	"time"
)

type PurgeOptions struct {
	Execute        bool
	IncludePending bool
	Force          bool
}

type PurgeScopeReport struct {
	GeneratedAt    time.Time      `json:"generated_at"`
	AsOf           time.Time      `json:"as_of"`
	PolicyRevision int            `json:"policy_revision"`
	Executed       bool           `json:"executed"`
	Mode           string         `json:"mode"`
	Filter         Filter         `json:"filter,omitempty"`
	Summary        Counts         `json:"summary"`
	Tenants        []GroupView    `json:"tenants"`
	Users          []GroupView    `json:"users"`
	Features       []GroupView    `json:"features"`
	Candidates     []ArtifactView `json:"candidates"`
}

func Purge(state *State, policy Policy, now, generatedAt time.Time, filter Filter, options PurgeOptions) (PurgeScopeReport, error) {
	if state == nil {
		return PurgeScopeReport{}, fmt.Errorf("state is required")
	}
	schedules, err := ScheduleAll(state, policy, now)
	if err != nil {
		return PurgeScopeReport{}, err
	}
	candidates := make([]Schedule, 0, len(schedules))
	for _, schedule := range schedules {
		if schedule.Purged || !filter.Match(schedule.Artifact) {
			continue
		}
		selected := options.Force || schedule.Status == StatusPurgeDue ||
			(options.IncludePending && schedule.Status == StatusPendingDelete)
		if selected {
			candidates = append(candidates, schedule)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Window.PurgeAt.Equal(candidates[j].Window.PurgeAt) {
			return candidates[i].Artifact.ID < candidates[j].Artifact.ID
		}
		return candidates[i].Window.PurgeAt.Before(candidates[j].Window.PurgeAt)
	})

	report := PurgeScopeReport{
		GeneratedAt:    generatedAt,
		AsOf:           now,
		PolicyRevision: policy.Revision,
		Executed:       options.Execute,
		Mode:           purgeMode(options),
		Filter:         filter,
		Candidates:     make([]ArtifactView, 0, len(candidates)),
	}
	tenantBuckets := map[string][]Schedule{}
	userBuckets := map[string][]Schedule{}
	featureBuckets := map[string][]Schedule{}
	for _, schedule := range candidates {
		report.Summary.Add(schedule)
		report.Candidates = append(report.Candidates, ViewOf(schedule))
		tenantBuckets[schedule.Artifact.TenantID] = append(tenantBuckets[schedule.Artifact.TenantID], schedule)
		userBuckets[schedule.Artifact.UserID] = append(userBuckets[schedule.Artifact.UserID], schedule)
		featureBuckets[schedule.Artifact.FeatureID] = append(featureBuckets[schedule.Artifact.FeatureID], schedule)
	}
	report.Tenants = buildGroups(tenantBuckets)
	report.Users = buildGroups(userBuckets)
	report.Features = buildGroups(featureBuckets)

	if options.Execute {
		reason := "到期硬清除"
		switch {
		case options.Force:
			reason = "强制清除"
		case options.IncludePending:
			reason = "包含恢复窗口对象的手动清除"
		}
		for _, schedule := range candidates {
			artifact := schedule.Artifact
			state.PurgeLedger = append(state.PurgeLedger, PurgeRecord{
				ArtifactID:     artifact.ID,
				TenantID:       artifact.TenantID,
				UserID:         artifact.UserID,
				FeatureID:      artifact.FeatureID,
				Kind:           artifact.Kind,
				PurgedAt:       now.UTC(),
				PolicyRevision: policy.Revision,
				Reason:         reason,
			})
		}
		state.UpdatedAt = now.UTC()
	}
	return report, nil
}

func purgeMode(options PurgeOptions) string {
	switch {
	case options.Force:
		return "force"
	case options.IncludePending:
		return "due_and_pending"
	default:
		return "due"
	}
}
