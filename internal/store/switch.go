package store

import (
	"fmt"

	"imageannotation/internal/domain"
)

// SwitchVersion archives every manual decision for the previous version and
// makes the new version active. Archived references are never applied again.
func (s *Store) SwitchVersion(imageID, newVersion, reason string) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	oldVersion := s.runtime.ActiveVersions[imageID]
	if oldVersion == "" {
		return "", 0, fmt.Errorf("图片 %q 尚未初始化", imageID)
	}
	if oldVersion == newVersion {
		return oldVersion, 0, nil
	}

	now := s.now().UTC()
	references := make([]domain.ManualReference, 0)
	kept := make([]domain.ManualRecord, 0, len(s.reviews.Records))
	for _, record := range s.reviews.Records {
		if record.ImageID == imageID && record.ImageVersion == oldVersion {
			references = append(references, record.Reference())
			continue
		}
		kept = append(kept, record)
	}
	s.reviews.Records = kept

	record := domain.InvalidationRecord{
		ID:            fmt.Sprintf("%s:%s_to_%s:%d", imageID, oldVersion, newVersion, now.UnixNano()),
		ImageID:       imageID,
		OldVersion:    oldVersion,
		NewVersion:    newVersion,
		Reason:        reason,
		InvalidatedAt: now,
		References:    references,
	}
	s.invalidations.Records = append(s.invalidations.Records, record)
	s.runtime.ActiveVersions[imageID] = newVersion
	if s.runtime.RecognitionRuns[imageID] == nil {
		s.runtime.RecognitionRuns[imageID] = map[string]int{}
	}
	if s.runtime.RecognitionRuns[imageID][newVersion] < 1 {
		s.runtime.RecognitionRuns[imageID][newVersion] = 1
	}

	if err := s.writeInvalidationsLocked(); err != nil {
		return "", 0, err
	}
	if err := s.writeReviewsLocked(); err != nil {
		return "", 0, err
	}
	if err := s.writeRuntimeLocked(); err != nil {
		return "", 0, err
	}
	return oldVersion, len(references), nil
}

func (s *Store) LastInvalidation(imageID string) (domain.InvalidationRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := len(s.invalidations.Records) - 1; index >= 0; index-- {
		record := s.invalidations.Records[index]
		if record.ImageID == imageID {
			record.References = append([]domain.ManualReference(nil), record.References...)
			return record, true
		}
	}
	return domain.InvalidationRecord{}, false
}
