package retention

import (
	"fmt"
	"strings"
)

func (s *Service) PlaceHold(request CreateHoldRequest, actor string) (LegalHold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "api"
	}
	recordID := strings.TrimSpace(request.RecordID)
	if recordID == "" {
		return LegalHold{}, invalidError("record_id is required")
	}
	reason := strings.TrimSpace(request.Reason)
	if reason == "" {
		return LegalHold{}, invalidError("reason is required for a legal hold")
	}
	record, found := s.findRecord(recordID)
	if !found {
		return LegalHold{}, notFoundError(fmt.Sprintf("record %q not found", recordID))
	}
	if record.Status == RecordPurged {
		if err := s.emitAudit("legal_hold_rejected_purged", actor, "denied", AuditEvent{
			RecordIDs: []string{recordID},
			Details:   map[string]any{"reason": reason, "error": "purged content cannot be restored"},
		}); err != nil {
			return LegalHold{}, err
		}
		return LegalHold{}, alreadyPurgedError("content is already purged and cannot be restored by a legal hold")
	}
	for _, hold := range s.holds {
		if hold.RecordID == recordID && hold.Status == HoldActive {
			if err := s.emitAudit("legal_hold_rejected_duplicate", actor, "denied", AuditEvent{
				RecordIDs: []string{recordID},
				HoldID:    hold.ID,
			}); err != nil {
				return LegalHold{}, err
			}
			return LegalHold{}, conflictError(fmt.Sprintf("record %q already has an active legal hold", recordID))
		}
	}
	id, err := newID("hold")
	if err != nil {
		return LegalHold{}, err
	}
	createdBy := strings.TrimSpace(request.CreatedBy)
	if createdBy == "" {
		createdBy = actor
	}
	hold := LegalHold{
		ID:        id,
		RecordID:  recordID,
		Reason:    reason,
		CreatedBy: createdBy,
		CreatedAt: s.now().UTC(),
		Status:    HoldActive,
	}
	nextHolds := append(append([]LegalHold{}, s.holds...), hold)
	if err := s.fs.saveHolds(nextHolds); err != nil {
		return LegalHold{}, err
	}
	s.holds = nextHolds
	if err := s.emitAudit("legal_hold_placed", actor, "success", AuditEvent{
		RecordIDs: []string{recordID},
		HoldID:    hold.ID,
		Details:   map[string]any{"reason": reason},
	}); err != nil {
		return LegalHold{}, err
	}
	return hold, nil
}

func (s *Service) ReleaseHold(holdID string, request ReleaseHoldRequest, actor string) (LegalHold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "api"
	}
	holdIndex := -1
	for index := range s.holds {
		if s.holds[index].ID == holdID {
			holdIndex = index
			break
		}
	}
	if holdIndex < 0 {
		return LegalHold{}, notFoundError(fmt.Sprintf("legal hold %q not found", holdID))
	}
	if s.holds[holdIndex].Status == HoldReleased {
		return LegalHold{}, conflictError(fmt.Sprintf("legal hold %q is already released", holdID))
	}
	releasedBy := strings.TrimSpace(request.ReleasedBy)
	if releasedBy == "" {
		releasedBy = actor
	}
	releasedAt := s.now().UTC()
	nextHolds := append([]LegalHold{}, s.holds...)
	nextHolds[holdIndex].Status = HoldReleased
	nextHolds[holdIndex].ReleasedAt = &releasedAt
	nextHolds[holdIndex].ReleasedBy = releasedBy
	if err := s.fs.saveHolds(nextHolds); err != nil {
		return LegalHold{}, err
	}
	s.holds = nextHolds
	hold := s.holds[holdIndex]
	if err := s.emitAudit("legal_hold_released", actor, "success", AuditEvent{
		RecordIDs: []string{hold.RecordID},
		HoldID:    hold.ID,
		Details:   map[string]any{"released_by": releasedBy},
	}); err != nil {
		return LegalHold{}, err
	}
	return hold, nil
}

func (s *Service) Holds() []LegalHold {
	s.mu.Lock()
	defer s.mu.Unlock()
	holds := make([]LegalHold, len(s.holds))
	copy(holds, s.holds)
	return holds
}

func (s *Service) findRecord(id string) (Record, bool) {
	for _, record := range s.records {
		if record.ID == id {
			return record, true
		}
	}
	return Record{}, false
}
