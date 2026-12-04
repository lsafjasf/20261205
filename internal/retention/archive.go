package retention

import (
	"fmt"
	"sort"
)

func (s *Service) Archive(actor string) ([]ArchiveEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "api"
	}
	activeHolds := make(map[string][]LegalHold)
	for _, hold := range s.holds {
		if hold.Status == HoldActive {
			activeHolds[hold.RecordID] = append(activeHolds[hold.RecordID], hold)
		}
	}
	entries := make([]ArchiveEntry, 0, len(s.records))
	for _, record := range s.records {
		entry := ArchiveEntry{
			ID:               record.ID,
			Kind:             record.Kind,
			SubjectID:        record.SubjectID,
			CreatedAt:        record.CreatedAt,
			ExpiresAt:        record.ExpiresAt,
			RetentionDays:    record.RetentionDays,
			Status:           record.Status,
			PurgedAt:         record.PurgedAt,
			DeletionBatchID:  record.DeletionBatchID,
			ContentAvailable: record.Status == RecordActive && record.Content != "",
			Metadata:         cloneStringMap(record.Metadata),
			ActiveHolds:      append([]LegalHold(nil), activeHolds[record.ID]...),
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})
	if err := s.emitAudit("archive_viewed", actor, "success", AuditEvent{
		Details: map[string]any{"record_count": len(entries)},
	}); err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *Service) ArchiveEntry(id, actor string) (ArchiveEntry, error) {
	entries, err := s.Archive(actor)
	if err != nil {
		return ArchiveEntry{}, err
	}
	for _, entry := range entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return ArchiveEntry{}, notFoundError(fmt.Sprintf("record %q not found", id))
}

func (s *Service) AuditEvents(limit int) ([]AuditEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fs.readAudit(limit)
}
