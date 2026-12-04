package simulator_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"content.safety/simulator/internal/mock"
	"content.safety/simulator/internal/model"
	"content.safety/simulator/internal/policy"
	"content.safety/simulator/internal/samples"
	"content.safety/simulator/internal/simulator"
	"content.safety/simulator/internal/snapshot"
)

func newTestService(t *testing.T) (*simulator.Service, *snapshot.Store) {
	t.Helper()
	store, err := snapshot.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service, err := simulator.NewService(
		samples.Fixed,
		mock.NewClassifier(),
		policy.Old,
		policy.New,
		store,
	)
	if err != nil {
		t.Fatal(err)
	}
	return service, store
}

func TestRunSeparatesBlockAndClassificationChanges(t *testing.T) {
	service, _ := newTestService(t)
	run, err := service.Run()
	if err != nil {
		t.Fatal(err)
	}

	if run.Summary.SampleCount != len(samples.Fixed) {
		t.Fatalf("sample count = %d, want %d", run.Summary.SampleCount, len(samples.Fixed))
	}
	if run.Summary.NewlyBlocked != 2 {
		t.Fatalf("newly blocked = %d, want 2", run.Summary.NewlyBlocked)
	}
	if run.Summary.Unblocked != 3 {
		t.Fatalf("unblocked = %d, want 3", run.Summary.Unblocked)
	}
	if run.Summary.ClassificationChanged != 5 {
		t.Fatalf("classification changed = %d, want 5", run.Summary.ClassificationChanged)
	}
	if run.Summary.HighRisk != 5 {
		t.Fatalf("high risk = %d, want 5", run.Summary.HighRisk)
	}
	if len(run.Changes) != 7 {
		t.Fatalf("changed samples = %d, want 7", len(run.Changes))
	}

	byID := changeMap(run)
	if !byID["medical-claim"].NewlyBlocked || !byID["medical-claim"].ClassificationChanged {
		t.Fatalf("medical claim must be newly blocked and reclassified: %+v", byID["medical-claim"])
	}
	if !byID["spam-promotion"].Unblocked || byID["spam-promotion"].ClassificationChanged {
		t.Fatalf("spam must be unblocked without reclassification: %+v", byID["spam-promotion"])
	}
	if !byID["political-commentary"].ClassificationChanged || byID["political-commentary"].Unblocked {
		t.Fatalf("politics must only be reclassified: %+v", byID["political-commentary"])
	}
	if _, exists := byID["terror-threat"]; exists {
		t.Fatal("unchanged high-risk sample must not appear in the diff")
	}
}

func TestSnapshotContainsBlockChangesAndHighRiskItems(t *testing.T) {
	service, _ := newTestService(t)
	run, err := service.Run()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(run.SnapshotFile); err != nil {
		t.Fatalf("snapshot file missing: %v", err)
	}
	data, err := os.ReadFile(run.SnapshotFile)
	if err != nil {
		t.Fatal(err)
	}
	var saved model.Snapshot
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.HighRiskIDs) != 5 {
		t.Fatalf("highRiskSampleIds length = %d, want 5", len(saved.HighRiskIDs))
	}
	if len(saved.Changes) != 7 {
		t.Fatalf("changes length = %d, want 7", len(saved.Changes))
	}
	if len(saved.BlockChanges.NewlyBlocked) != 2 || len(saved.BlockChanges.Unblocked) != 3 {
		t.Fatalf("saved block changes = %d/%d, want 2/3",
			len(saved.BlockChanges.NewlyBlocked), len(saved.BlockChanges.Unblocked))
	}
	if len(saved.ClassificationChanges) != 5 {
		t.Fatalf("saved classification changes = %d, want 5", len(saved.ClassificationChanges))
	}
	if len(saved.HighRiskItems) != 5 {
		t.Fatalf("saved highRiskItems length = %d, want 5", len(saved.HighRiskItems))
	}
	var blockChanges, highRiskItems int
	for _, change := range saved.Changes {
		if change.NewlyBlocked || change.Unblocked {
			blockChanges++
		}
		if change.HighRisk {
			highRiskItems++
		}
	}
	if blockChanges != 5 {
		t.Fatalf("block change items = %d, want 5", blockChanges)
	}
	if highRiskItems != 5 {
		t.Fatalf("high risk items = %d, want 5", highRiskItems)
	}
}

func TestReleaseRequiresEveryHighRiskReview(t *testing.T) {
	service, _ := newTestService(t)
	run, err := service.Run()
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Release(run.ID, "release-manager")
	var reviewErr *simulator.ReviewRequiredError
	if !errors.As(err, &reviewErr) {
		t.Fatalf("release error = %v, want ReviewRequiredError", err)
	}
	if len(reviewErr.SampleIDs) != 5 {
		t.Fatalf("unreviewed sample count = %d, want 5", len(reviewErr.SampleIDs))
	}

	for _, sampleID := range reviewErr.SampleIDs {
		if _, err := service.Review(run.ID, sampleID, "safety-reviewer", "确认差异"); err != nil {
			t.Fatalf("review %s: %v", sampleID, err)
		}
	}
	run, err = service.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Release.Status != "ready" {
		t.Fatalf("release status = %q, want ready", run.Release.Status)
	}
	if run.Summary.HighRiskReviewed != 5 {
		t.Fatalf("high risk reviewed = %d, want 5", run.Summary.HighRiskReviewed)
	}
	for _, item := range run.HighRiskItems {
		if item.Review == nil {
			t.Fatalf("highRiskItems entry %s does not contain its review", item.SampleID)
		}
	}

	released, err := service.Release(run.ID, "release-manager")
	if err != nil {
		t.Fatal(err)
	}
	if released.Release.Status != "released" || released.Release.ReleasedAt == nil {
		t.Fatalf("release state = %+v, want released with timestamp", released.Release)
	}
	if _, err := service.Review(run.ID, "medical-claim", "later-reviewer", "迟到的复核"); !errors.Is(err, simulator.ErrReleased) {
		t.Fatalf("review after release error = %v, want ErrReleased", err)
	}
}

func changeMap(run *model.Snapshot) map[string]model.DiffItem {
	changes := make(map[string]model.DiffItem, len(run.Changes))
	for _, change := range run.Changes {
		changes[change.SampleID] = change
	}
	return changes
}
