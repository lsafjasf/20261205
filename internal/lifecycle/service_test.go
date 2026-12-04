package lifecycle

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"attachmentlifecycle/internal/mocksample"
	"attachmentlifecycle/internal/model"
	"attachmentlifecycle/internal/store"
)

type testClock struct {
	at time.Time
}

func (c *testClock) Now() time.Time { return c.at }

func newTestService(t *testing.T, dir string) (*Service, *store.Store, *testClock) {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "store"))
	if err != nil {
		t.Fatal(err)
	}
	parser, err := mocksample.New()
	if err != nil {
		t.Fatal(err)
	}
	clock := &testClock{at: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	svc, err := New(st, parser, Options{
		ObjectDir: filepath.Join(dir, "objects"),
		Now:       clock.Now,
		IDs: func(prefix, seed string) string {
			return stableID(prefix, seed, 24)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, clock
}

func createReady(t *testing.T, svc *Service, clock *testClock, op string, size int64) model.Attachment {
	t.Helper()
	clock.at = time.Date(2026, 12, 5, 9, 1, 0, 0, time.UTC)
	att, _, err := svc.CreateUpload(CreateInput{
		OperationID: op,
		Filename:    op + ".txt",
		ContentType: "text/plain",
		Size:        size,
	})
	if err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(2 * time.Minute)
	if _, err := svc.CompleteUpload(att.ID); err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(2 * time.Minute)
	if _, err := svc.ParseAttachment(att.ID); err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(2 * time.Minute)
	returned, err := svc.IndexAttachment(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	return returned
}

func TestLifecycleKeepsReferencedFileThenDeletesAfterRecheck(t *testing.T) {
	dir := t.TempDir()
	svc, _, clock := newTestService(t, dir)
	att := createReady(t, svc, clock, "ref-main", 64)
	if att.State != model.StateReferencing {
		t.Fatalf("state = %s, want referencing", att.State)
	}

	clock.at = clock.at.Add(2 * time.Minute)
	taskRef, _, err := svc.AddReference(att.ID, "task", "task-42")
	if err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(2 * time.Minute)
	answerRef, _, err := svc.AddReference(att.ID, "answer", "answer-77")
	if err != nil {
		t.Fatal(err)
	}
	if taskRef.ID == answerRef.ID {
		t.Fatal("references should be distinct")
	}

	clock.at = clock.at.Add(2 * time.Minute)
	if _, err := svc.QueueCleanup(att.ID); err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(time.Minute)
	kept, err := svc.ProcessCleanup(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if kept.Deleted || kept.Attachment.State != model.StateReferenced {
		t.Fatalf("cleanup should keep referenced attachment: %+v", kept)
	}
	if kept.Check.Outcome != "kept" || len(kept.Check.References) != 2 {
		t.Fatalf("bad kept check: %+v", kept.Check)
	}
	if svc.QuotaSummary().UsedBytes != 64 {
		t.Fatalf("quota used = %d, want 64", svc.QuotaSummary().UsedBytes)
	}

	clock.at = clock.at.Add(time.Minute)
	if _, err := svc.RemoveReference(att.ID, taskRef.ID); err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(time.Minute)
	out, err := svc.RemoveReference(att.ID, answerRef.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != model.StateReferencing {
		t.Fatalf("state = %s, want referencing", out.State)
	}

	clock.at = clock.at.Add(time.Minute)
	deleted, err := svc.Cleanup(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !deleted.Deleted || deleted.Attachment.State != model.StateDeleted {
		t.Fatalf("cleanup should delete unreferenced attachment: %+v", deleted)
	}
	if deleted.Check.Outcome != "deleted" || len(deleted.Check.References) != 0 {
		t.Fatalf("bad deleted check: %+v", deleted.Check)
	}
	if got := svc.QuotaSummary().UsedBytes; got != 0 {
		t.Fatalf("quota used = %d, want 0", got)
	}
	_, _, index, hasTemp, hasBlob, hasIndex := svc.ObjectKeys(att.ID)
	if hasTemp || hasBlob || hasIndex {
		t.Fatalf("objects should be removed: temp=%v blob=%v index=%v", hasTemp, hasBlob, hasIndex)
	}
	if index == "" {
		t.Fatal("index key should still be derivable")
	}

	replay, err := svc.Replay(att.ID, clock.at)
	if err != nil {
		t.Fatal(err)
	}
	if len(replay.Replay.ReferenceChecks) != 2 {
		t.Fatalf("checks = %d, want 2", len(replay.Replay.ReferenceChecks))
	}
	if len(replay.Replay.QuotaRecords) != 3 {
		t.Fatalf("quota records = %d, want 3", len(replay.Replay.QuotaRecords))
	}

	parser, _ := mocksample.New()
	reopened, err := store.Open(filepath.Join(dir, "store"))
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := New(reopened, parser, Options{
		ObjectDir: filepath.Join(dir, "objects"),
		Now:       clock.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if restarted.QuotaSummary().UsedBytes != 0 {
		t.Fatalf("restart quota used = %d", restarted.QuotaSummary().UsedBytes)
	}
	again, err := restarted.Replay(att.ID, clock.at)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Replay.ReferenceChecks) != 2 {
		t.Fatal("reference checks were not persisted")
	}
}

func TestCancelCleansTempAndRefundsOnce(t *testing.T) {
	dir := t.TempDir()
	svc, _, clock := newTestService(t, dir)
	clock.at = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	att, _, err := svc.CreateUpload(CreateInput{
		OperationID: "cancel-me",
		Filename:    "scratch.txt",
		ContentType: "text/plain",
		Size:        32,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := svc.QuotaSummary().UsedBytes; got != 32 {
		t.Fatalf("quota used = %d, want 32", got)
	}
	_, _, _, hasTemp, _, _ := svc.ObjectKeys(att.ID)
	if !hasTemp {
		t.Fatal("temp object was not created")
	}

	clock.at = clock.at.Add(2 * time.Minute)
	cancelled, err := svc.CancelUpload(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.State != model.StateCancelled {
		t.Fatalf("state = %s, want cancelled", cancelled.State)
	}
	if got := svc.QuotaSummary().UsedBytes; got != 0 {
		t.Fatalf("quota used = %d, want 0", got)
	}
	_, _, _, hasTemp, hasBlob, hasIndex := svc.ObjectKeys(att.ID)
	if hasTemp || hasBlob || hasIndex {
		t.Fatal("cancel left an object behind")
	}

	if _, err := svc.CancelUpload(att.ID); err != nil {
		t.Fatal(err)
	}
	_, _, q := svc.Ledger()
	releaseCount := 0
	for _, rec := range q.Records {
		if rec.Action == "release" {
			releaseCount++
			if rec.Reason != "user cancelled upload" {
				t.Fatalf("release reason = %q", rec.Reason)
			}
		}
	}
	if releaseCount != 1 {
		t.Fatalf("release records = %d, want 1", releaseCount)
	}
}

func TestQuotaReserveAndCommitAreIdempotent(t *testing.T) {
	dir := t.TempDir()
	svc, st, clock := newTestService(t, dir)
	clock.at = time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC)
	input := CreateInput{OperationID: "retry-safe", Filename: "safe.txt", ContentType: "text/plain", Size: 64}
	first, created, err := svc.CreateUpload(input)
	if err != nil || !created {
		t.Fatalf("create: created=%v err=%v", created, err)
	}
	second, created, err := svc.CreateUpload(input)
	if err != nil {
		t.Fatal(err)
	}
	if created || second.ID != first.ID {
		t.Fatalf("duplicate operation created a second attachment: %+v", second)
	}
	if got := svc.QuotaSummary().UsedBytes; got != 64 {
		t.Fatalf("quota used = %d, want 64", got)
	}
	if _, err := svc.CompleteUpload(first.ID); err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(time.Minute)
	if _, err := svc.CompleteUpload(first.ID); err != nil {
		t.Fatal(err)
	}
	if got := svc.QuotaSummary().UsedBytes; got != 64 {
		t.Fatalf("commit double-counted quota: %d", got)
	}

	_, _, q := st.Docs()
	commitCount := 0
	for _, rec := range q.Records {
		if rec.Action == "commit" {
			commitCount++
		}
	}
	if commitCount != 1 {
		t.Fatalf("commit records = %d, want 1", commitCount)
	}
}

func TestRecoveryIgnoresDuplicateReserveRecords(t *testing.T) {
	dir := t.TempDir()
	svc, st, clock := newTestService(t, dir)
	clock.at = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	att, _, err := svc.CreateUpload(CreateInput{OperationID: "crash-retry", Filename: "retry.txt", ContentType: "text/plain", Size: 100})
	if err != nil {
		t.Fatal(err)
	}
	_, _, q := st.Docs()
	q.Records = append(q.Records, model.QuotaRecord{
		ID:           "reserve:crash-retry:duplicate",
		OperationID:  "crash-retry",
		AttachmentID: att.ID,
		Action:       "reserve",
		Bytes:        100,
		Reason:       "simulated crash retry",
		At:           clock.at,
	})
	q.UsedBytes = 200
	raw, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "store", "quota.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(filepath.Join(dir, "store"))
	if err != nil {
		t.Fatal(err)
	}
	parser, _ := mocksample.New()
	recovered, err := New(reopened, parser, Options{
		ObjectDir: filepath.Join(dir, "objects"),
		Now:       clock.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := recovered.QuotaSummary().UsedBytes; got != 100 {
		t.Fatalf("recovered quota = %d, want 100", got)
	}
}

func TestParseFailureComesFromLocalMockAndQueuesCleanup(t *testing.T) {
	dir := t.TempDir()
	svc, _, clock := newTestService(t, dir)
	clock.at = time.Date(2026, 12, 5, 13, 0, 0, 0, time.UTC)
	att, _, err := svc.CreateUpload(CreateInput{
		OperationID: "broken",
		Filename:    "broken.pdf",
		ContentType: "application/pdf",
		Size:        10,
	})
	if err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(time.Minute)
	if _, err := svc.CompleteUpload(att.ID); err != nil {
		t.Fatal(err)
	}
	clock.at = clock.at.Add(time.Minute)
	parsed, err := svc.ParseAttachment(att.ID)
	var failure *ParseFailure
	if !errors.As(err, &failure) {
		t.Fatalf("expected ParseFailure, got %v", err)
	}
	if parsed.State != model.StatePendingCleanup {
		t.Fatalf("state = %s, want pending_cleanup", parsed.State)
	}
	if !strings.Contains(parsed.FailureReason, "mock sample: truncated PDF header") {
		t.Fatalf("failure = %q", parsed.FailureReason)
	}

	clock.at = clock.at.Add(time.Minute)
	result, err := svc.Cleanup(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Deleted || result.Attachment.State != model.StateDeleted {
		t.Fatalf("parse-failure cleanup did not delete: %+v", result)
	}
	if got := svc.QuotaSummary().UsedBytes; got != 0 {
		t.Fatalf("quota used = %d, want 0", got)
	}
}
