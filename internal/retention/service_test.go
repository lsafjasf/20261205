package retention

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time {
	return c.now
}

func (c *testClock) Advance(duration time.Duration) {
	c.now = c.now.Add(duration)
}

func newTestService(t *testing.T, clock *testClock, batchSize int) *Service {
	t.Helper()
	service, err := NewService(t.TempDir(), WithClock(clock.Now))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if batchSize > 0 {
		_, err := service.UpdatePolicy(PolicyPatch{BatchSize: &batchSize}, "test")
		if err != nil {
			t.Fatalf("UpdatePolicy: %v", err)
		}
	}
	return service
}

func createTestRecord(t *testing.T, service *Service, id string, kind Kind, createdAt time.Time, content string) Record {
	t.Helper()
	record, err := service.CreateRecord(CreateRecordRequest{
		ID:        id,
		Kind:      kind,
		SubjectID: "subject-" + id,
		CreatedAt: createdAt.Format(time.RFC3339),
		Content:   content,
		Metadata:  map[string]string{"source": "test"},
	}, "tester")
	if err != nil {
		t.Fatalf("CreateRecord(%s): %v", id, err)
	}
	return record
}

func TestPolicyAppliesIndependentDurations(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	service := newTestService(t, clock, 0)
	created := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	wantDays := map[Kind]int{
		KindSession:    service.Policy().SessionDays,
		KindPrompt:     service.Policy().PromptDays,
		KindAttachment: service.Policy().AttachmentDays,
		KindEvalSample: service.Policy().EvalSampleDays,
	}
	for index, kind := range allKinds {
		record := createTestRecord(t, service, fmt.Sprintf("record-%d", index), kind, created, "content")
		if record.RetentionDays != wantDays[kind] {
			t.Fatalf("%s retention days = %d, want %d", kind, record.RetentionDays, wantDays[kind])
		}
		wantExpiry := created.Add(time.Duration(wantDays[kind]) * 24 * time.Hour)
		if !record.ExpiresAt.Equal(wantExpiry) {
			t.Fatalf("%s expiry = %s, want %s", kind, record.ExpiresAt, wantExpiry)
		}
	}
	if wantDays[KindAttachment] == wantDays[KindEvalSample] {
		t.Fatal("test requires distinct default periods")
	}
}

func TestCleanupBatchesPersistAndInvalidateLocalCache(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	service := newTestService(t, clock, 2)
	old := clock.now.Add(-365 * 24 * time.Hour)
	for index := 0; index < 5; index++ {
		createTestRecord(t, service, fmt.Sprintf("expired-%d", index), KindPrompt, old, "secret prompt")
	}
	createTestRecord(t, service, "fresh", KindPrompt, clock.now, "fresh prompt")

	result, err := service.Cleanup("cleanup-agent")
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if result.PurgedCount != 5 {
		t.Fatalf("purged = %d, want 5", result.PurgedCount)
	}
	if len(result.Batches) != 3 {
		t.Fatalf("batches = %d, want 3", len(result.Batches))
	}
	for _, batch := range result.Batches {
		if batch.Status != BatchCompleted {
			t.Fatalf("batch %s status = %s", batch.ID, batch.Status)
		}
		if !batch.CacheInvalidated || !batch.CacheVerified {
			t.Fatalf("batch %s cache flags = %v/%v", batch.ID, batch.CacheInvalidated, batch.CacheVerified)
		}
	}

	entries, err := service.cache.entries()
	if err != nil {
		t.Fatalf("read cache: %v", err)
	}
	if _, exists := entries["fresh"]; !exists {
		t.Fatal("fresh cache entry was removed")
	}
	for index := 0; index < 5; index++ {
		if _, exists := entries[fmt.Sprintf("expired-%d", index)]; exists {
			t.Fatalf("expired-%d still exists in local cache mock", index)
		}
	}
}

func TestCleanupSavesDurableJSONFiles(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	dir := t.TempDir()
	service, err := NewService(dir, WithClock(clock.Now))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	batchSize := 1
	if _, err := service.UpdatePolicy(PolicyPatch{BatchSize: &batchSize}, "test"); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	createTestRecord(t, service, "expired-1", KindAttachment, clock.now.Add(-30*24*time.Hour), "attachment")
	createTestRecord(t, service, "expired-2", KindSession, clock.now.Add(-200*24*time.Hour), "session")
	if _, err := service.Cleanup("test"); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}

	var batchPayload batchesFile
	if err := readRequiredJSON(filepath.Join(dir, "deletion_batches.json"), &batchPayload); err != nil {
		t.Fatalf("deletion_batches.json: %v", err)
	}
	if len(batchPayload.Batches) != 2 {
		t.Fatalf("saved batches = %d, want 2", len(batchPayload.Batches))
	}
	var recordPayload recordsFile
	if err := readRequiredJSON(filepath.Join(dir, "records.json"), &recordPayload); err != nil {
		t.Fatalf("records.json: %v", err)
	}
	for _, record := range recordPayload.Records {
		if record.Status != RecordPurged || record.Content != "" || record.PurgedAt == nil {
			t.Fatalf("record %s was not durably purged: %+v", record.ID, record)
		}
	}

	reloaded, err := NewService(dir)
	if err != nil {
		t.Fatalf("reload service: %v", err)
	}
	batches := reloaded.Batches()
	if len(batches) != 2 {
		t.Fatalf("reloaded batches = %d, want 2", len(batches))
	}
}

func TestLegalHoldPausesCleanupAndCannotRestorePurgedContent(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	service := newTestService(t, clock, 1)
	old := clock.now.Add(-365 * 24 * time.Hour)
	createTestRecord(t, service, "held", KindSession, old, "held content")
	createTestRecord(t, service, "free", KindPrompt, old, "free content")

	hold, err := service.PlaceHold(CreateHoldRequest{
		RecordID: "held",
		Reason:   "litigation preservation",
	}, "legal")
	if err != nil {
		t.Fatalf("PlaceHold: %v", err)
	}
	result, err := service.Cleanup("cleanup-agent")
	if err != nil {
		t.Fatalf("Cleanup with hold: %v", err)
	}
	if result.PurgedCount != 1 || result.SkippedHeld != 1 {
		t.Fatalf("cleanup result = %+v", result)
	}
	held, err := service.Record("held")
	if err != nil {
		t.Fatalf("Record(held): %v", err)
	}
	if held.Status != RecordActive || held.Content != "held content" {
		t.Fatalf("held record was changed: %+v", held)
	}

	if _, err := service.ReleaseHold(hold.ID, ReleaseHoldRequest{ReleasedBy: "legal"}, "legal"); err != nil {
		t.Fatalf("ReleaseHold: %v", err)
	}
	result, err = service.Cleanup("cleanup-agent")
	if err != nil {
		t.Fatalf("Cleanup after release: %v", err)
	}
	if result.PurgedCount != 1 {
		t.Fatalf("purged after release = %d, want 1", result.PurgedCount)
	}
	purged, err := service.Record("held")
	if err != nil {
		t.Fatalf("Record(purged held): %v", err)
	}
	if purged.Content != "" || purged.Status != RecordPurged {
		t.Fatalf("purged record retains content: %+v", purged)
	}
	_, err = service.PlaceHold(CreateHoldRequest{RecordID: "held", Reason: "late hold"}, "legal")
	var domainErr *DomainError
	if !errors.As(err, &domainErr) || domainErr.Code != CodeAlreadyPurged {
		t.Fatalf("late hold error = %v, want already_purged", err)
	}
	if purged.Content != "" {
		t.Fatal("late legal hold restored purged content")
	}
}

func TestCleanupFailsClosedWhenCacheCannotBeVerified(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	dir := t.TempDir()
	service, err := NewService(dir, WithClock(clock.Now))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	createTestRecord(t, service, "expired", KindPrompt, clock.now.Add(-365*24*time.Hour), "must survive failed cleanup")
	cachePath := filepath.Join(dir, "cache_mock.json")
	if err := os.WriteFile(cachePath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("corrupt cache: %v", err)
	}

	if _, err := service.Cleanup("test"); err == nil {
		t.Fatal("Cleanup succeeded with an unreadable cache mock")
	}
	record, err := service.Record("expired")
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if record.Status != RecordActive || record.Content == "" {
		t.Fatalf("failed cleanup purged content: %+v", record)
	}
}

func readRequiredJSON(path string, destination any) error {
	payload, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(payload, destination)
}
