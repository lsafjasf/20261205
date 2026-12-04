package service

import (
	"fmt"

	"imageannotation/internal/domain"
	"imageannotation/internal/scene"
)

func (s *Service) Recognize(imageID, baseVersion string) (domain.OperationResult, error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	active, err := s.currentVersion(imageID)
	if err != nil {
		return domain.OperationResult{}, err
	}
	if err := s.checkBaseVersion(baseVersion, active); err != nil {
		return domain.OperationResult{}, err
	}
	run, err := s.store.IncrementRecognitionRun(imageID, active)
	if err != nil {
		return domain.OperationResult{}, err
	}
	workspace, err := s.buildWorkspace(imageID, active, run)
	if err != nil {
		return domain.OperationResult{}, err
	}
	notice := fmt.Sprintf(
		"第 %d 轮识别完成：检出 %d 个区域，保留 %d 个人工确认区域。",
		workspace.Recognition.Run, workspace.Recognition.Detected,
		workspace.Recognition.PreservedManual,
	)
	return domain.OperationResult{Workspace: workspace, Notice: notice}, nil
}

func (s *Service) ActivateVersion(imageID, baseVersion, newVersion string) (domain.OperationResult, error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if _, err := s.catalog.Version(imageID, newVersion); err != nil {
		return domain.OperationResult{}, &ValidationError{Message: err.Error()}
	}
	active, err := s.currentVersion(imageID)
	if err != nil {
		return domain.OperationResult{}, err
	}
	if err := s.checkBaseVersion(baseVersion, active); err != nil {
		return domain.OperationResult{}, err
	}
	if active == newVersion {
		workspace, err := s.buildWorkspace(imageID, active, s.store.RecognitionRun(imageID, active))
		if err != nil {
			return domain.OperationResult{}, err
		}
		return domain.OperationResult{
			Workspace: workspace,
			Notice:    fmt.Sprintf("图片已经是 %s 版本。", newVersion),
		}, nil
	}
	oldVersion, invalidated, err := s.store.SwitchVersion(imageID, newVersion, "image_version_changed")
	if err != nil {
		return domain.OperationResult{}, err
	}
	workspace, err := s.buildWorkspace(imageID, newVersion, s.store.RecognitionRun(imageID, newVersion))
	if err != nil {
		return domain.OperationResult{}, err
	}
	notice := fmt.Sprintf(
		"图片版本 %s → %s 已生效，%d 个人工区域引用已归档失效；重新识别不会恢复旧版本记录。",
		oldVersion, newVersion, invalidated,
	)
	return domain.OperationResult{Workspace: workspace, Notice: notice}, nil
}

func (s *Service) ImagePNG(imageID, version string) ([]byte, error) {
	imageVersion, err := s.catalog.Version(imageID, version)
	if err != nil {
		return nil, err
	}
	key := imageID + "@" + version
	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	if data, ok := s.images[key]; ok {
		return data, nil
	}
	img, err := scene.Render(imageID, version, imageVersion.Width, imageVersion.Height)
	if err != nil {
		return nil, err
	}
	data, err := scene.EncodePNG(img)
	if err != nil {
		return nil, err
	}
	s.images[key] = data
	return data, nil
}
