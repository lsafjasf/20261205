// Package service orchestrates the drift-guard workflow: validation, drift
// detection, local-mock impact preview, preview-gated remediation and the
// approval JSON queue. It is shared by the CLI and the read-only web page.
package service

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/lsafjasf/driftguard/internal/baseline"
	"github.com/lsafjasf/driftguard/internal/drift"
	"github.com/lsafjasf/driftguard/internal/mock"
	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/remediate"
	"github.com/lsafjasf/driftguard/internal/seed"
	"github.com/lsafjasf/driftguard/internal/state"
	"github.com/lsafjasf/driftguard/internal/validate"
)

// Service wires the workspace root to the detection/preview/remediation steps.
type Service struct {
	Root *state.Root
}

// New opens (and creates) the data workspace.
func New(dataDir string) (*Service, error) {
	root, err := state.Open(dataDir)
	if err != nil {
		return nil, err
	}
	return &Service{Root: root}, nil
}

// EnsureSeeded seeds the deterministic demo tenant when no data exists yet.
func (s *Service) EnsureSeeded() error {
	if s.Root.HasData() {
		return nil
	}
	_, err := seed.Seed(s.Root, false)
	return err
}

func (s *Service) loadBaselineAndActual(tenant string) (*model.Baseline, *model.ActualState, error) {
	baseline, err := s.Root.Baselines.Latest(tenant)
	if err != nil {
		return nil, nil, err
	}
	actual, err := s.Root.LoadActual(tenant)
	if err != nil {
		return nil, nil, err
	}
	return baseline, actual, nil
}

// Detect validates the actual config, runs drift detection and persists the
// timestamped plus latest drift reports.
func (s *Service) Detect(tenant string) (*model.Report, error) {
	baseline, actual, err := s.loadBaselineAndActual(tenant)
	if err != nil {
		return nil, err
	}
	issues := validate.ValidateActual(*actual)
	report := drift.Detect(baseline, actual, issues, time.Now())
	if _, _, err := s.Root.WriteDriftReport(report, state.Stamp(time.Now())); err != nil {
		return nil, err
	}
	return report, nil
}

// Preview runs detection then replays the local mock traffic and persists
// the impact preview artifacts.
func (s *Service) Preview(tenant string) (*mock.PreviewResult, error) {
	baseline, actual, err := s.loadBaselineAndActual(tenant)
	if err != nil {
		return nil, err
	}
	issues := validate.ValidateActual(*actual)
	report := drift.Detect(baseline, actual, issues, time.Now())
	preview := mock.NewReplayer().Replay(tenant, baseline.Config, actual.Config, report.Drifts, time.Now())
	if _, err := s.WritePreview(preview); err != nil {
		return nil, err
	}
	return preview, nil
}

// WritePreview persists a preview result (timestamped + latest).
func (s *Service) WritePreview(preview *mock.PreviewResult) (string, error) {
	dir := s.Root.ReportsDir(preview.TenantID)
	stamp := state.Stamp(time.Now())
	tsPath := filepath.Join(dir, "impact-preview-"+stamp+".json")
	latestPath := filepath.Join(dir, "impact-preview-latest.json")
	if err := state.WriteJSONAtomic(tsPath, preview); err != nil {
		return "", err
	}
	if err := state.WriteJSONAtomic(latestPath, preview); err != nil {
		return "", err
	}
	return tsPath, nil
}

// FixOutcome bundles everything produced by one ordered fix run.
type FixOutcome struct {
	Report    *model.Report
	Preview   *mock.PreviewResult
	FixReport *model.FixReport
	Queue     *model.ApprovalQueue
}

// Fix enforces the required order: detect → validate → local-mock preview →
// auto-fix safe fields → write approval JSON. Baseline files are never
// modified; their SHA-256 before/after is recorded in the fix report.
func (s *Service) Fix(tenant string, dryRun bool) (*FixOutcome, error) {
	startedAt := time.Now()
	base, actual, err := s.loadBaselineAndActual(tenant)
	if err != nil {
		return nil, err
	}
	issues := validate.ValidateActual(*actual)
	if validate.HasErrors(issues) {
		return nil, fmt.Errorf("租户 %s 实际配置校验存在 error 级问题，拒绝修复：%d 个错误", tenant, countErrors(issues))
	}

	detectedAt := time.Now()
	report := drift.Detect(base, actual, issues, detectedAt)
	driftArtifact := ""
	if !dryRun {
		tsPath, _, err := s.Root.WriteDriftReport(report, state.Stamp(detectedAt))
		if err != nil {
			return nil, err
		}
		driftArtifact = tsPath
	}

	previewStarted := time.Now()
	preview := mock.NewReplayer().Replay(tenant, base.Config, actual.Config, report.Drifts, time.Now())
	previewCompleted := time.Now()
	previewArtifact := ""
	if !dryRun {
		previewArtifact, err = s.WritePreview(preview)
		if err != nil {
			return nil, err
		}
	}

	baselinePath := s.Root.Baselines.FilePath(tenant, base.Version)
	hashBefore, err := baseline.FileHash(baselinePath)
	if err != nil {
		return nil, err
	}

	fixStarted := time.Now()
	var applied []model.AppliedFix
	backupPath := ""
	queue := remediate.BuildApprovalQueue(tenant, report.Drifts, preview, time.Now())
	approvalFile := ""

	if dryRun {
		applied = remediate.PlanAutoFixes(report.Drifts, time.Now())
	} else {
		backupPath, err = s.Root.BackupActual(tenant, state.Stamp(time.Now()))
		if err != nil {
			return nil, err
		}
		applied, err = remediate.ApplyAutoFixes(actual, report.Drifts, time.Now())
		if err != nil {
			return nil, err
		}
		if fixedIssues := validate.ValidateConfig(actual.Config); validate.HasErrors(fixedIssues) {
			return nil, fmt.Errorf("自动修复后配置未通过标准库校验（备份：%s）", backupPath)
		}
		if err := s.Root.SaveActual(actual); err != nil {
			return nil, err
		}
		approvalFile, err = s.Root.WriteApprovalQueue(queue, state.Stamp(time.Now()))
		if err != nil {
			return nil, err
		}
		_ = s.Root.AppendApprovalHistory(tenant, map[string]any{
			"at":         time.Now().Format(time.RFC3339),
			"event":      "approval-queue-created",
			"queueId":    queue.QueueID,
			"count":      queue.Count,
			"driftCount": report.Summary.Total,
			"autoFixed":  len(applied),
		})
	}

	hashAfter, err := baseline.FileHash(baselinePath)
	if err != nil {
		return nil, err
	}
	completedAt := time.Now()
	fr := &model.FixReport{
		TenantID:           tenant,
		StartedAt:          startedAt.Format(time.RFC3339),
		DetectedAt:         detectedAt.Format(time.RFC3339),
		PreviewStartedAt:   previewStarted.Format(time.RFC3339),
		PreviewCompletedAt: previewCompleted.Format(time.RFC3339),
		FixStartedAt:       fixStarted.Format(time.RFC3339),
		CompletedAt:        completedAt.Format(time.RFC3339),
		DryRun:             dryRun,
		BaselineVersion:    base.Version,
		BaselineSHA256:     base.SHA256,
		BaselineFile:       baselinePath,
		BaselineHashBefore: hashBefore,
		BaselineHashAfter:  hashAfter,
		BaselinePreserved:  hashBefore == hashAfter,
		ActualFile:         s.Root.ActualPath(tenant),
		ActualBackup:       backupPath,
		PreviewArtifact:    previewArtifact,
		DriftArtifact:      driftArtifact,
		ApprovalFile:       approvalFile,
		Applied:            applied,
		ApprovalCount:      queue.Count,
		ApprovalIDs:        approvalIDList(queue),
		Message:            buildFixMessage(dryRun, len(applied), queue.Count, hashBefore == hashAfter),
	}
	if !dryRun {
		if _, _, err := s.Root.WriteFixReport(fr, state.Stamp(completedAt)); err != nil {
			return nil, err
		}
	}
	return &FixOutcome{Report: report, Preview: preview, FixReport: fr, Queue: queue}, nil
}

// DecideApproval marks one approval item approved/rejected in the stable JSON
// queue and appends an append-only history record. Baselines remain unchanged.
func (s *Service) DecideApproval(tenant, approvalID, decision, by, note string) (*model.ApprovalQueue, error) {
	queue, err := s.Root.LoadApprovalQueue(tenant)
	if err != nil {
		return nil, err
	}
	found := false
	for i := range queue.Items {
		if queue.Items[i].ApprovalID != approvalID {
			continue
		}
		queue.Items[i].Status = decision
		queue.Items[i].DecidedAt = time.Now().Format(time.RFC3339)
		queue.Items[i].DecidedBy = by
		queue.Items[i].DecisionNote = note
		found = true
		break
	}
	if !found {
		return nil, fmt.Errorf("审批项 %s 不存在于 %s", approvalID, s.Root.ApprovalQueuePath(tenant))
	}
	pending := 0
	for _, item := range queue.Items {
		if item.Status == "pending" {
			pending++
		}
	}
	if pending == 0 {
		queue.Status = "decided"
	}
	queue.UpdatedAt = time.Now().Format(time.RFC3339)
	if err := state.WriteJSONAtomic(s.Root.ApprovalQueuePath(tenant), queue); err != nil {
		return nil, err
	}
	_ = s.Root.AppendApprovalHistory(tenant, map[string]any{
		"at": time.Now().Format(time.RFC3339), "event": "approval-decision",
		"approvalId": approvalID, "decision": decision, "by": by, "note": note,
	})
	return queue, nil
}

func countErrors(issues []model.Issue) int {
	n := 0
	for _, issue := range issues {
		if issue.Level == "error" {
			n++
		}
	}
	return n
}

func approvalIDList(q *model.ApprovalQueue) []string {
	ids := make([]string, 0, len(q.Items))
	for _, item := range q.Items {
		ids = append(ids, item.ApprovalID)
	}
	return ids
}

func buildFixMessage(dryRun bool, applied, approval int, preserved bool) string {
	mode := "正式修复"
	if dryRun {
		mode = "预演（dry-run，未写入任何文件）"
	}
	return fmt.Sprintf("%s：自动恢复 %d 项护栏漂移，%d 项无法自动修复的差异已进入审批 JSON；基线保留=%t",
		mode, applied, approval, preserved)
}
