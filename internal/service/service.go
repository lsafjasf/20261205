// Package service coordinates the mock recognizer, original-image renderer and
// JSON-backed human review store.
package service

import (
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"imageannotation/internal/domain"
	"imageannotation/internal/mock"
	"imageannotation/internal/store"
)

type Service struct {
	store   *store.Store
	catalog mock.Catalog
	now     func() time.Time

	stateMu  sync.RWMutex
	imagesMu sync.Mutex
	images   map[string][]byte
}

func New(st *store.Store, catalog mock.Catalog) *Service {
	return newService(st, catalog, time.Now)
}

func newService(st *store.Store, catalog mock.Catalog, now func() time.Time) *Service {
	return &Service{
		store:   st,
		catalog: catalog,
		now:     now,
		images:  map[string][]byte{},
	}
}

func (s *Service) Catalog() mock.Catalog {
	return s.catalog
}

func (s *Service) Store() *store.Store {
	return s.store
}

func (s *Service) ActiveVersion(imageID string) (string, error) {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.currentVersion(imageID)
}

type StaleVersionError struct {
	Expected string
	Current  string
}

func (e *StaleVersionError) Error() string {
	return fmt.Sprintf("旧区域引用已失效：客户端版本 %q，当前版本 %q", e.Expected, e.Current)
}

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

var ErrRegionNotFound = errors.New("区域不存在")
var ErrInvalidAction = errors.New("当前区域状态不允许该操作")

func (s *Service) currentVersion(imageID string) (string, error) {
	defaultVersion, err := s.catalog.DefaultVersion(imageID)
	if err != nil {
		return "", err
	}
	return s.store.InitializeImage(imageID, defaultVersion)
}

func (s *Service) checkBaseVersion(base, current string) error {
	if base == "" {
		return &ValidationError{Message: "缺少 baseVersion，无法校验旧区域引用"}
	}
	if base != current {
		return &StaleVersionError{Expected: base, Current: current}
	}
	return nil
}

func (s *Service) Workspace(imageID, requestedVersion string) (domain.Workspace, error) {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	active, err := s.currentVersion(imageID)
	if err != nil {
		return domain.Workspace{}, err
	}
	if requestedVersion != "" && requestedVersion != active {
		return domain.Workspace{}, &StaleVersionError{Expected: requestedVersion, Current: active}
	}
	return s.buildWorkspace(imageID, active, s.store.RecognitionRun(imageID, active))
}

func (s *Service) buildWorkspace(imageID, version string, run int) (domain.Workspace, error) {
	image, err := s.catalog.Image(imageID)
	if err != nil {
		return domain.Workspace{}, err
	}
	imageVersion, err := s.catalog.Version(imageID, version)
	if err != nil {
		return domain.Workspace{}, err
	}
	detected, err := s.catalog.Recognize(imageID, version, run)
	if err != nil {
		return domain.Workspace{}, err
	}
	for _, region := range detected {
		if err := region.BBox.Validate(imageVersion.Width, imageVersion.Height); err != nil {
			return domain.Workspace{}, fmt.Errorf("mock 区域 %s 坐标无效: %w", region.ID, err)
		}
	}
	records := s.store.ManualRecords(imageID, version)
	regions, preserved := mergeRegions(detected, records)
	stats := statsFor(regions)
	return domain.Workspace{
		Image: domain.ImageInfo{
			ID:           image.ID,
			Title:        image.Title,
			Version:      imageVersion.Name,
			VersionLabel: imageVersion.Label,
			VersionNote:  imageVersion.Note,
			Width:        imageVersion.Width,
			Height:       imageVersion.Height,
			ImageURL: fmt.Sprintf("/api/images/%s/versions/%s/image",
				url.PathEscape(image.ID), url.PathEscape(imageVersion.Name)),
		},
		Regions: regions,
		Stats:   stats,
		Recognition: domain.RecognitionMeta{
			Run:             run,
			Detected:        len(detected),
			PreservedManual: preserved,
		},
	}, nil
}

func statsFor(regions []domain.Region) domain.Stats {
	stats := domain.Stats{Total: len(regions)}
	for _, region := range regions {
		switch region.Status {
		case domain.StatusConfirmed:
			stats.Confirmed++
		case domain.StatusDeleted:
			stats.Deleted++
		default:
			stats.Pending++
		}
		if region.TextSupplemented {
			stats.Supplemented++
		}
	}
	return stats
}
