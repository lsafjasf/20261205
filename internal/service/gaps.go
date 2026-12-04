package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"retirementcalendar/internal/domain"
)

type gapProbeResult struct {
	result domain.ProbeResult
	err    error
}

func (s *Service) GapReport(ctx context.Context, asOf, modelID string) (domain.GapReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buildGapReport(ctx, s.state, asOf, modelID)
}

func (s *Service) SimulateGaps(ctx context.Context, asOf, modelID string) (domain.GapReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := cloneState(s.state)
	report, err := s.buildGapReport(ctx, s.state, asOf, modelID)
	if err != nil {
		return domain.GapReport{}, err
	}
	err = s.mutate(func(state *domain.State) error {
		ref, err := s.writeSnapshot(state, "gap", report.AsOf, before, report, map[string]string{
			"as_of":    report.AsOf,
			"model_id": modelID,
			"blocking": fmt.Sprintf("%d", report.Summary.Blocking),
		})
		if err != nil {
			return err
		}
		report.SnapshotID = ref.ID
		return nil
	})
	if err != nil {
		return domain.GapReport{}, err
	}
	return report, nil
}

func (s *Service) buildGapReport(ctx context.Context, state domain.State, asOf, modelID string) (domain.GapReport, error) {
	report := domain.GapReport{
		GeneratedAt: s.now().UTC(),
		ModelID:     strings.TrimSpace(modelID),
	}
	if strings.TrimSpace(asOf) == "" {
		asOf = s.now().Format(time.DateOnly)
	}
	parsedAsOf, err := time.Parse(time.DateOnly, asOf)
	if err != nil {
		return report, fmt.Errorf("as_of 必须是 YYYY-MM-DD: %w", err)
	}
	report.AsOf = parsedAsOf.Format(time.DateOnly)
	probeCache := make(map[string]gapProbeResult)

	for _, dependency := range state.Dependencies {
		if report.ModelID != "" && dependency.ModelID != report.ModelID {
			continue
		}
		oldModel, oldFound := s.findModel(state, dependency.ModelID)
		_, targetFound := s.findModel(state, dependency.TargetModelID)
		item := domain.GapItem{
			DependencyID:         dependency.ID,
			Kind:                 dependency.Kind,
			Name:                 dependency.Name,
			OldModelID:           dependency.ModelID,
			TargetModelID:        dependency.TargetModelID,
			RequiredCapabilities: append([]string(nil), dependency.RequiredCapabilities...),
			MigrationState:       dependency.MigrationState,
			BatchID:              dependency.BatchID,
			Status:               domain.GapUnmigrated,
			Reasons:              []string{},
		}
		if oldFound {
			item.RetirementDate = oldModel.RetirementDate
			if retirement, err := time.Parse(time.DateOnly, oldModel.RetirementDate); err == nil {
				days := int(retirement.Sub(parsedAsOf).Hours() / 24)
				item.DaysToRetirement = days
				item.Immediate = retirement.Before(parsedAsOf.AddDate(0, 0, 1))
				if item.Immediate {
					item.Reasons = append(item.Reasons, "退役日期已到，缺口现在就会发生")
				}
			}
		} else {
			item.Status = domain.GapUnknownSource
			item.Blocking = true
			item.Reasons = append(item.Reasons, "当前模型版本不在日历中")
			item.Compatibility = domain.Compatibility{
				ModelID:  dependency.TargetModelID,
				State:    domain.CompatibilityUnknown,
				Reasons:  []string{"无法验证目标能力：当前模型未知"},
				Checks:   []domain.CapabilityCheck{},
				ProbedAt: report.GeneratedAt,
			}
			report.Items = append(report.Items, item)
			continue
		}

		if targetFound {
			cacheEntry, cached := probeCache[dependency.TargetModelID]
			if !cached {
				cacheEntry.result, cacheEntry.err = s.probe(ctx, dependency.TargetModelID)
				probeCache[dependency.TargetModelID] = cacheEntry
			}
			item.Compatibility = domain.AssessCompatibility(
				dependency.TargetModelID,
				dependency.RequiredCapabilities,
				cacheEntry.result,
				cacheEntry.err,
			)
		} else {
			item.Compatibility = domain.Compatibility{
				ModelID:  dependency.TargetModelID,
				State:    domain.CompatibilityUnknown,
				Reasons:  []string{"目标模型不在日历中，能力未知"},
				Checks:   makeUnknownChecks(dependency.RequiredCapabilities),
				ProbedAt: report.GeneratedAt,
			}
		}
		s.classifyGap(state, oldModel, targetFound, &item)
		report.Items = append(report.Items, item)
	}
	report.Items = domain.SortedGapItems(report.Items)
	report.Summary = domain.SummarizeGaps(report.Items)
	return report, nil
}

func (s *Service) probe(ctx context.Context, modelID string) (domain.ProbeResult, error) {
	if s.prober == nil {
		return domain.ProbeResult{ModelID: modelID, Status: "unknown"}, fmt.Errorf("能力探测器未配置")
	}
	return s.prober.Probe(ctx, modelID)
}

func (s *Service) classifyGap(state domain.State, oldModel domain.Model, targetFound bool, item *domain.GapItem) {
	if oldModel.Status == domain.ModelRetired && item.MigrationState != domain.MigrationMigrated {
		item.Reasons = append(item.Reasons, "旧模型已经下线，但该依赖仍未迁移")
	}
	if item.MigrationState == domain.MigrationMigrated {
		item.Blocking = true
		switch {
		case !targetFound:
			item.Status = domain.GapUnknownTarget
			item.Reasons = append(item.Reasons, "已迁移依赖的目标模型不在日历中")
			return
		case item.Compatibility.State == domain.CompatibilityMissing:
			item.Status = domain.GapMissingCapability
			item.Reasons = append(item.Reasons, "迁移后能力复验发现目标模型缺少所需能力")
			return
		case item.Compatibility.State == domain.CompatibilityUnknown:
			item.Status = domain.GapUnknownCapability
			item.Reasons = append(item.Reasons, "迁移后能力复验结果未知，不能视为兼容")
			return
		}
		batch, found := s.findBatch(state, item.BatchID)
		switch {
		case found && batch.State == domain.BatchVerified:
			item.Status = domain.GapReady
			item.BatchState = batch.State
			item.Blocking = false
		case found:
			item.Status = domain.GapUnverified
			item.BatchState = batch.State
			item.Blocking = true
			item.Reasons = append(item.Reasons, fmt.Sprintf("迁移批次状态为 %s，尚未验证", batch.State))
		default:
			item.Status = domain.GapUnverified
			item.Blocking = true
			item.Reasons = append(item.Reasons, "依赖已迁移但没有可验证的迁移批次")
		}
		return
	}

	item.Blocking = true
	switch {
	case !targetFound:
		item.Status = domain.GapUnknownTarget
	case item.Compatibility.State == domain.CompatibilityMissing:
		item.Status = domain.GapMissingCapability
	case item.Compatibility.State == domain.CompatibilityUnknown:
		item.Status = domain.GapUnknownCapability
	default:
		item.Status = domain.GapUnmigrated
		item.Reasons = append(item.Reasons, "依赖仍由旧模型服务，迁移批次尚未完成")
	}
	if item.BatchID != "" {
		if batch, found := s.findBatch(state, item.BatchID); found {
			item.BatchState = batch.State
			if batch.State == domain.BatchPaused {
				item.Reasons = append(item.Reasons, "迁移批次已暂停，未迁移请求继续由旧模型服务")
			}
		}
	}
}

func makeUnknownChecks(capabilities []string) []domain.CapabilityCheck {
	checks := make([]domain.CapabilityCheck, 0, len(capabilities))
	for _, capability := range capabilities {
		checks = append(checks, domain.CapabilityCheck{
			Capability: capability,
			State:      domain.CompatibilityUnknown,
		})
	}
	return checks
}

func (s *Service) Probe(ctx context.Context, modelID string, required []string) (domain.Compatibility, error) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return domain.Compatibility{}, fmt.Errorf("model_id 不能为空")
	}
	probeResult, err := s.probe(ctx, modelID)
	return domain.AssessCompatibility(modelID, domain.UniqueCapabilities(required), probeResult, err), nil
}
