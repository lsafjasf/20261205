package retention

import (
	"errors"
	"fmt"
	"sort"
)

// Cleanup purges every eligible expired record in fixed-size batches. Each
// batch is persisted, and its cache entries are invalidated and reread before
// any content is cleared.
func (s *Service) Cleanup(actor string) (CleanupResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor == "" {
		actor = "system"
	}
	startedAt := s.now().UTC()
	activeHolds := make(map[string]bool)
	for _, hold := range s.holds {
		if hold.Status == HoldActive {
			activeHolds[hold.RecordID] = true
		}
	}

	now := s.now()
	expired := make([]int, 0)
	skippedHeld := 0
	for index, record := range s.records {
		if !record.IsExpired(now) {
			continue
		}
		if activeHolds[record.ID] {
			skippedHeld++
			continue
		}
		expired = append(expired, index)
	}
	sort.Slice(expired, func(i, j int) bool {
		left := s.records[expired[i]]
		right := s.records[expired[j]]
		if left.ExpiresAt.Equal(right.ExpiresAt) {
			return left.ID < right.ID
		}
		return left.ExpiresAt.Before(right.ExpiresAt)
	})

	result := CleanupResult{
		StartedAt:   startedAt,
		Batches:     []DeletionBatch{},
		SkippedHeld: skippedHeld,
	}
	batchSize := s.policy.BatchSize
	for offset := 0; offset < len(expired); offset += batchSize {
		end := offset + batchSize
		if end > len(expired) {
			end = len(expired)
		}
		indexes := expired[offset:end]
		batch, purged, err := s.purgeBatch(indexes, actor)
		result.Batches = append(result.Batches, batch)
		if err != nil {
			result.CompletedAt = s.now().UTC()
			return result, err
		}
		result.PurgedCount += purged
	}

	result.CompletedAt = s.now().UTC()
	if err := s.emitAudit("cleanup_completed", actor, "success", AuditEvent{
		Details: map[string]any{
			"purged_count": result.PurgedCount,
			"batch_count":  len(result.Batches),
			"skipped_held": result.SkippedHeld,
		},
	}); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) purgeBatch(indexes []int, actor string) (DeletionBatch, int, error) {
	batchID, err := newID("batch")
	if err != nil {
		return DeletionBatch{}, 0, err
	}
	recordIDs := make([]string, 0, len(indexes))
	for _, index := range indexes {
		recordIDs = append(recordIDs, s.records[index].ID)
	}
	batch := DeletionBatch{
		ID:           batchID,
		StartedAt:    s.now().UTC(),
		Status:       BatchRunning,
		RecordIDs:    recordIDs,
		PurgedCounts: map[Kind]int{},
	}
	batchIndex := len(s.batches)
	s.batches = append(s.batches, batch)
	if err := s.fs.saveBatches(s.batches); err != nil {
		s.batches = s.batches[:batchIndex]
		return batch, 0, fmt.Errorf("save running deletion batch: %w", err)
	}
	if err := s.emitAudit("cleanup_batch_started", actor, "success", AuditEvent{
		BatchID:   batch.ID,
		RecordIDs: recordIDs,
	}); err != nil {
		return batch, 0, err
	}

	if err := s.cache.invalidateAndVerify(recordIDs); err != nil {
		batch.Status = BatchFailed
		batch.Error = err.Error()
		completedAt := s.now().UTC()
		batch.CompletedAt = &completedAt
		s.batches[batchIndex] = batch
		saveErr := s.fs.saveBatches(s.batches)
		auditErr := s.emitAudit("cache_invalidation_failed", actor, "failure", AuditEvent{
			BatchID:   batch.ID,
			RecordIDs: recordIDs,
			Details:   map[string]any{"error": err.Error()},
		})
		if saveErr != nil || auditErr != nil {
			return batch, 0, errors.Join(err, saveErr, auditErr)
		}
		return batch, 0, err
	}
	batch.CacheInvalidated = true
	batch.CacheVerified = true

	purgeTime := s.now().UTC()
	nextRecords := make([]Record, len(s.records))
	copy(nextRecords, s.records)
	for _, index := range indexes {
		record := &nextRecords[index]
		batch.PurgedCounts[record.Kind]++
		record.Status = RecordPurged
		record.Content = ""
		record.PurgedAt = &purgeTime
		record.DeletionBatchID = batch.ID
	}
	if err := s.fs.saveRecords(nextRecords); err != nil {
		batch.Status = BatchFailed
		batch.Error = err.Error()
		completedAt := s.now().UTC()
		batch.CompletedAt = &completedAt
		s.batches[batchIndex] = batch
		saveErr := s.fs.saveBatches(s.batches)
		auditErr := s.emitAudit("cleanup_batch_failed", actor, "failure", AuditEvent{
			BatchID:   batch.ID,
			RecordIDs: recordIDs,
			Details:   map[string]any{"error": err.Error()},
		})
		if saveErr != nil || auditErr != nil {
			return batch, 0, errors.Join(err, saveErr, auditErr)
		}
		return batch, 0, err
	}
	s.records = nextRecords

	batch.Status = BatchCompleted
	completedAt := s.now().UTC()
	batch.CompletedAt = &completedAt
	s.batches[batchIndex] = batch
	if err := s.fs.saveBatches(s.batches); err != nil {
		return batch, len(recordIDs), fmt.Errorf("save completed deletion batch: %w", err)
	}
	if err := s.emitAudit("cache_invalidated", actor, "success", AuditEvent{
		BatchID:   batch.ID,
		RecordIDs: recordIDs,
		Details:   map[string]any{"verified": true},
	}); err != nil {
		return batch, len(recordIDs), err
	}
	if err := s.emitAudit("cleanup_batch_completed", actor, "success", AuditEvent{
		BatchID:   batch.ID,
		RecordIDs: recordIDs,
	}); err != nil {
		return batch, len(recordIDs), err
	}
	return batch, len(recordIDs), nil
}

func (s *Service) Batches() []DeletionBatch {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneBatches(s.batches)
}

func cloneBatches(source []DeletionBatch) []DeletionBatch {
	batches := make([]DeletionBatch, len(source))
	for index, batch := range source {
		batches[index] = batch
		batches[index].RecordIDs = append([]string(nil), batch.RecordIDs...)
		counts := make(map[Kind]int, len(batch.PurgedCounts))
		for kind, count := range batch.PurgedCounts {
			counts[kind] = count
		}
		batches[index].PurgedCounts = counts
	}
	return batches
}
