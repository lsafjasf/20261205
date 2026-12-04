package store

import "imageannotation/internal/domain"

// InitializeImage returns the persisted active version, creating it with
// defaultVersion when this image is seen for the first time.
func (s *Store) InitializeImage(imageID, defaultVersion string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, ok := s.runtime.ActiveVersions[imageID]
	if !ok || active == "" {
		active = defaultVersion
		s.runtime.ActiveVersions[imageID] = active
		if err := s.writeRuntimeLocked(); err != nil {
			return "", err
		}
	}
	if s.ensureRunLocked(imageID, active) {
		if err := s.writeRuntimeLocked(); err != nil {
			return "", err
		}
	}
	return active, nil
}

func (s *Store) ActiveVersion(imageID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	version, ok := s.runtime.ActiveVersions[imageID]
	return version, ok && version != ""
}

func (s *Store) RecognitionRun(imageID, version string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	run := s.runtime.RecognitionRuns[imageID][version]
	if run < 1 {
		return 1
	}
	return run
}

func (s *Store) IncrementRecognitionRun(imageID, version string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime.RecognitionRuns[imageID] == nil {
		s.runtime.RecognitionRuns[imageID] = map[string]int{}
	}
	run := s.runtime.RecognitionRuns[imageID][version]
	if run < 1 {
		run = 1
	}
	run++
	s.runtime.RecognitionRuns[imageID][version] = run
	if err := s.writeRuntimeLocked(); err != nil {
		return 0, err
	}
	return run, nil
}

func (s *Store) ManualRecords(imageID, version string) []domain.ManualRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := make([]domain.ManualRecord, 0)
	for _, record := range s.reviews.Records {
		if record.ImageID == imageID && record.ImageVersion == version {
			records = append(records, domain.CloneManualRecord(record))
		}
	}
	return records
}

func (s *Store) FindManualRecord(imageID, version, regionID string) (domain.ManualRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, record := range s.reviews.Records {
		if record.ImageID == imageID && record.ImageVersion == version && record.RegionID == regionID {
			return domain.CloneManualRecord(record), true
		}
	}
	return domain.ManualRecord{}, false
}

func (s *Store) UpsertManualRecord(record domain.ManualRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record = domain.CloneManualRecord(record)
	for index := range s.reviews.Records {
		existing := s.reviews.Records[index]
		if existing.ImageID == record.ImageID &&
			existing.ImageVersion == record.ImageVersion &&
			existing.RegionID == record.RegionID {
			s.reviews.Records[index] = record
			return s.writeReviewsLocked()
		}
	}
	s.reviews.Records = append(s.reviews.Records, record)
	return s.writeReviewsLocked()
}

func (s *Store) RemoveManualRecord(imageID, version, regionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, record := range s.reviews.Records {
		if record.ImageID == imageID && record.ImageVersion == version && record.RegionID == regionID {
			s.reviews.Records = append(s.reviews.Records[:index], s.reviews.Records[index+1:]...)
			return s.writeReviewsLocked()
		}
	}
	return nil
}

func (s *Store) ActiveVersions() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	versions := make(map[string]string, len(s.runtime.ActiveVersions))
	for imageID, version := range s.runtime.ActiveVersions {
		versions[imageID] = version
	}
	return versions
}

func (s *Store) Counts() (reviews, invalidations int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reviews.Records), len(s.invalidations.Records)
}

func (s *Store) ensureRunLocked(imageID, version string) bool {
	if s.runtime.RecognitionRuns[imageID] == nil {
		s.runtime.RecognitionRuns[imageID] = map[string]int{version: 1}
		return true
	}
	if s.runtime.RecognitionRuns[imageID][version] < 1 {
		s.runtime.RecognitionRuns[imageID][version] = 1
		return true
	}
	return false
}
