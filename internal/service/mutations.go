package service

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"imageannotation/internal/domain"
)

const (
	ActionConfirm = "confirm"
	ActionEdit    = "edit"
	ActionDelete  = "delete"
	ActionRestore = "restore"
)

type Mutation struct {
	BaseVersion string  `json:"baseVersion"`
	Action      string  `json:"action"`
	Text        *string `json:"text"`
}

func (s *Service) MutateRegion(imageID, regionID string, mutation Mutation) (domain.OperationResult, error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	active, err := s.currentVersion(imageID)
	if err != nil {
		return domain.OperationResult{}, err
	}
	if err := s.checkBaseVersion(mutation.BaseVersion, active); err != nil {
		return domain.OperationResult{}, err
	}
	workspace, err := s.buildWorkspace(imageID, active, s.store.RecognitionRun(imageID, active))
	if err != nil {
		return domain.OperationResult{}, err
	}
	region, ok := findRegion(workspace.Regions, regionID)
	if !ok {
		return domain.OperationResult{}, ErrRegionNotFound
	}
	existing, hasRecord := s.store.FindManualRecord(imageID, active, regionID)
	now := s.now().UTC()
	record := domain.ManualRecord{
		ImageID:      imageID,
		ImageVersion: active,
		RegionID:     regionID,
		CreatedAt:    now,
	}
	if hasRecord {
		record = existing
	}
	record.UpdatedAt = now

	notice := ""
	switch mutation.Action {
	case ActionConfirm:
		notice, err = confirmRegion(&record, region, mutation.Text, hasRecord, now)
	case ActionEdit:
		notice, err = editRegion(&record, region, mutation.Text, now)
	case ActionDelete:
		notice, err = deleteRegion(&record, region, now)
	case ActionRestore:
		restored, restoreErr := restoreRegion(&record, region, s.store)
		if restoreErr != nil {
			return domain.OperationResult{}, restoreErr
		}
		if !restored {
			workspace, buildErr := s.buildWorkspace(imageID, active, s.store.RecognitionRun(imageID, active))
			if buildErr != nil {
				return domain.OperationResult{}, buildErr
			}
			return domain.OperationResult{Workspace: workspace, Notice: "区域已恢复为待确认状态。"}, nil
		}
		notice = fmt.Sprintf("已恢复「%s」。", region.Label)
	default:
		return domain.OperationResult{}, &ValidationError{Message: fmt.Sprintf("未知操作 %q", mutation.Action)}
	}
	if err != nil {
		return domain.OperationResult{}, err
	}
	if err := s.store.UpsertManualRecord(record); err != nil {
		return domain.OperationResult{}, err
	}
	workspace, err = s.buildWorkspace(imageID, active, s.store.RecognitionRun(imageID, active))
	if err != nil {
		return domain.OperationResult{}, err
	}
	return domain.OperationResult{Workspace: workspace, Notice: notice}, nil
}

func confirmRegion(record *domain.ManualRecord, region domain.Region, text *string, hasRecord bool, now time.Time) (string, error) {
	if region.Status == domain.StatusDeleted {
		return "", ErrInvalidAction
	}
	value, err := normalizedText(text, region.Text)
	if err != nil {
		return "", err
	}
	supplemented := region.TextSupplemented || (hasRecord && record.TextOverride != nil) || value != region.Text
	region.Text = value
	region.Status = domain.StatusConfirmed
	region.TextSupplemented = supplemented
	if supplemented {
		override := value
		record.TextOverride = &override
	}
	record.Confirmed = true
	record.Deleted = false
	record.Region = region
	if record.ConfirmedAt == nil {
		record.ConfirmedAt = &now
	}
	return fmt.Sprintf("已确认「%s」，后续重新识别会保留该区域。", region.Label), nil
}

func editRegion(record *domain.ManualRecord, region domain.Region, text *string, _ time.Time) (string, error) {
	if region.Status == domain.StatusDeleted {
		return "", ErrInvalidAction
	}
	value, err := normalizedText(text, region.Text)
	if err != nil {
		return "", err
	}
	override := value
	record.TextOverride = &override
	record.Deleted = false
	region.Text = value
	region.TextSupplemented = true
	if record.Confirmed {
		region.Status = domain.StatusConfirmed
	} else {
		region.Status = domain.StatusPending
	}
	record.Region = region
	return fmt.Sprintf("已保存「%s」的补充说明。", region.Label), nil
}

func deleteRegion(record *domain.ManualRecord, region domain.Region, _ time.Time) (string, error) {
	if region.Status == domain.StatusDeleted {
		return fmt.Sprintf("「%s」已经是删除状态。", region.Label), nil
	}
	record.Deleted = true
	region.Status = domain.StatusDeleted
	record.Region = region
	return fmt.Sprintf("已删除「%s」，重新识别不会复活该人工删除记录。", region.Label), nil
}

func restoreRegion(record *domain.ManualRecord, region domain.Region, st interface {
	RemoveManualRecord(imageID, version, regionID string) error
}) (bool, error) {
	if region.Status != domain.StatusDeleted {
		return false, nil
	}
	record.Deleted = false
	if record.Confirmed {
		record.Region.Status = domain.StatusConfirmed
		return true, nil
	}
	if record.TextOverride == nil {
		if err := st.RemoveManualRecord(record.ImageID, record.ImageVersion, record.RegionID); err != nil {
			return false, err
		}
		return false, nil
	}
	record.Region.Status = domain.StatusPending
	return true, nil
}

func normalizedText(text *string, fallback string) (string, error) {
	value := fallback
	if text != nil {
		value = *text
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", &ValidationError{Message: "文字说明不能为空"}
	}
	if utf8.RuneCountInString(value) > 2000 {
		return "", &ValidationError{Message: "文字说明不能超过 2000 个字符"}
	}
	return value, nil
}

func findRegion(regions []domain.Region, regionID string) (domain.Region, bool) {
	for _, region := range regions {
		if region.ID == regionID {
			return region, true
		}
	}
	return domain.Region{}, false
}
