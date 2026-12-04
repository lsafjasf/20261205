package page

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"retention-sim/internal/retention"
)

type PolicyRow struct {
	Scope      string
	Key        string
	Prompt     string
	Attachment string
	Summary    string
	Recovery   string
}

type ArtifactRow struct {
	ID               string
	Label            string
	Kind             string
	CreatedAt        string
	DeleteAt         string
	RecoverableUntil string
	PurgeAt          string
	Retention        string
	Recovery         string
	RecoverySource   string
	RetentionSource  string
	Status           string
	StatusClass      string
	PurgedAt         string
	PurgedPolicy     int
}

type GroupData struct {
	Key    string
	Counts retention.Counts
	Rows   []ArtifactRow
}

type HistoryRow struct {
	Revision  int
	UpdatedAt string
	Reason    string
	Current   bool
}

type Data struct {
	GeneratedAt    string
	AsOf           string
	PolicyRevision int
	PolicyReason   string
	Summary        retention.Counts
	PolicyRows     []PolicyRow
	History        []HistoryRow
	Tenants        []GroupData
	Users          []GroupData
	Features       []GroupData
}

func Render(report retention.PreviewReport, policy retention.Policy, history []retention.Policy) ([]byte, error) {
	data := buildData(report, policy, history)
	var output bytes.Buffer
	if err := pageTemplate.Execute(&output, data); err != nil {
		return nil, fmt.Errorf("render policy page: %w", err)
	}
	return output.Bytes(), nil
}

func buildData(report retention.PreviewReport, policy retention.Policy, history []retention.Policy) Data {
	return Data{
		GeneratedAt:    timeText(report.GeneratedAt),
		AsOf:           timeText(report.AsOf),
		PolicyRevision: report.PolicyRevision,
		PolicyReason:   policy.Reason,
		Summary:        report.Summary,
		PolicyRows:     buildPolicyRows(policy),
		History:        buildHistory(policy, history),
		Tenants:        buildGroups(report.Tenants),
		Users:          buildGroups(report.Users),
		Features:       buildGroups(report.Features),
	}
}

func buildHistory(policy retention.Policy, history []retention.Policy) []HistoryRow {
	all := append(append([]retention.Policy(nil), history...), policy)
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].Revision > all[j].Revision
	})
	rows := make([]HistoryRow, 0, len(all))
	for _, revision := range all {
		rows = append(rows, HistoryRow{
			Revision:  revision.Revision,
			UpdatedAt: timeText(revision.UpdatedAt),
			Reason:    revision.Reason,
			Current:   revision.Revision == policy.Revision,
		})
	}
	return rows
}

func buildPolicyRows(policy retention.Policy) []PolicyRow {
	rows := []PolicyRow{{
		Scope:      "默认",
		Key:        "所有对象",
		Prompt:     spanText(policy.Defaults.Prompt),
		Attachment: spanText(policy.Defaults.Attachment),
		Summary:    spanText(policy.Defaults.Summary),
		Recovery:   spanText(policy.Defaults.Recovery),
	}}
	rows = appendPolicyRows(rows, "功能", policy.Features)
	rows = appendPolicyRows(rows, "租户", policy.Tenants)
	rows = appendPolicyRows(rows, "用户", policy.Users)
	return rows
}

func appendPolicyRows(rows []PolicyRow, scope string, rules map[string]retention.Rules) []PolicyRow {
	keys := retention.SortedKeys(rules)
	for _, key := range keys {
		value := rules[key]
		rows = append(rows, PolicyRow{
			Scope:      scope,
			Key:        key,
			Prompt:     spanText(value.Prompt),
			Attachment: spanText(value.Attachment),
			Summary:    spanText(value.Summary),
			Recovery:   spanText(value.Recovery),
		})
	}
	return rows
}

func buildGroups(groups []retention.GroupView) []GroupData {
	result := make([]GroupData, 0, len(groups))
	for _, group := range groups {
		data := GroupData{Key: group.Key, Counts: group.Counts, Rows: make([]ArtifactRow, 0, len(group.Artifacts))}
		for _, artifact := range group.Artifacts {
			purgedAt := ""
			if artifact.PurgedAt != nil {
				purgedAt = timeText(*artifact.PurgedAt)
			}
			data.Rows = append(data.Rows, ArtifactRow{
				ID:               artifact.ID,
				Label:            artifact.Label,
				Kind:             kindText(artifact.Kind),
				CreatedAt:        timeText(artifact.CreatedAt),
				DeleteAt:         timeText(artifact.DeleteAt),
				RecoverableUntil: timeText(artifact.RecoverableUntil),
				PurgeAt:          timeText(artifact.PurgeAt),
				Retention:        spanText(&artifact.Retention),
				Recovery:         spanText(&artifact.Recovery),
				RetentionSource:  sourceText(artifact.RetentionSource),
				RecoverySource:   sourceText(artifact.RecoverySource),
				Status:           statusText(artifact.Status),
				StatusClass:      statusClass(artifact.Status),
				PurgedAt:         purgedAt,
				PurgedPolicy:     artifact.PurgedPolicyRevision,
			})
		}
		result = append(result, data)
	}
	return result
}

func spanText(span *retention.Span) string {
	if span == nil {
		return "继承"
	}
	duration := span.Duration()
	switch {
	case duration == 0:
		return "立即"
	case duration%(24*time.Hour) == 0:
		return fmt.Sprintf("%dd", duration/(24*time.Hour))
	case duration%time.Hour == 0:
		return fmt.Sprintf("%dh", duration/time.Hour)
	case duration%time.Minute == 0:
		return fmt.Sprintf("%dm", duration/time.Minute)
	default:
		return duration.String()
	}
}

func timeText(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.UTC().Format("2006-01-02 15:04 MST")
}

func sourceText(source string) string {
	switch {
	case source == "", source == "default":
		return "默认"
	case strings.HasPrefix(source, "user:"):
		return "用户 " + strings.TrimPrefix(source, "user:")
	case strings.HasPrefix(source, "tenant:"):
		return "租户 " + strings.TrimPrefix(source, "tenant:")
	case strings.HasPrefix(source, "feature:"):
		return "功能 " + strings.TrimPrefix(source, "feature:")
	default:
		return source
	}
}

func statusText(status retention.Status) string {
	switch status {
	case retention.StatusActive:
		return "生效中"
	case retention.StatusPendingDelete:
		return "待删除 · 可恢复"
	case retention.StatusPurgeDue:
		return "待硬清除"
	case retention.StatusPurged:
		return "已清除"
	default:
		return string(status)
	}
}

func statusClass(status retention.Status) string {
	switch status {
	case retention.StatusActive:
		return "active"
	case retention.StatusPendingDelete:
		return "pending"
	case retention.StatusPurgeDue:
		return "due"
	case retention.StatusPurged:
		return "purged"
	default:
		return "unknown"
	}
}

func kindText(kind retention.Kind) string {
	switch kind {
	case retention.KindPrompt:
		return "提示词"
	case retention.KindAttachment:
		return "附件"
	case retention.KindSummary:
		return "派生摘要"
	default:
		return string(kind)
	}
}
