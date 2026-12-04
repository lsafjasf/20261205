package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"retirementcalendar/internal/domain"
	"retirementcalendar/internal/store"
)

type fakeProber struct {
	models map[string]domain.ProbeResult
}

func (f *fakeProber) Probe(_ context.Context, modelID string) (domain.ProbeResult, error) {
	result, ok := f.models[modelID]
	if !ok {
		return domain.ProbeResult{ModelID: modelID, Status: "unknown", Source: "fake"}, nil
	}
	result.ModelID = modelID
	return result, nil
}

func testService(t *testing.T) *Service {
	t.Helper()
	storage := store.New(t.TempDir())
	prober := &fakeProber{models: map[string]domain.ProbeResult{
		"next-llm-2": {
			Status:       "ok",
			Capabilities: []string{"text.generate", "json.mode", "streaming"},
			Source:       "fake",
		},
		"next-agent-3": {
			Status:              "ok",
			Capabilities:        []string{"text.generate", "tool.call", "parallel_tool_call"},
			UnknownCapabilities: []string{"parallel_tool_call"},
			Source:              "fake",
		},
		"next-embed-2": {
			Status:       "ok",
			Capabilities: []string{"embeddings", "rerank"},
			Source:       "fake",
		},
	}}
	fixed := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	svc, err := NewWithClock(storage, prober, func() time.Time { return fixed })
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestBatchPauseVerifyRollbackAndRequestRouting(t *testing.T) {
	svc := testService(t)
	batch, err := svc.CreateBatch(BatchInput{
		Name:          "LLM 文本迁移",
		FromModelID:   "legacy-llm-1",
		ToModelID:     "next-llm-2",
		DependencyIDs: []string{"support-reply-prompt", "reply-quality-eval"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if batch.State != domain.BatchDraft || len(batch.Baseline) != 2 {
		t.Fatalf("unexpected batch: %+v", batch)
	}
	if _, err := svc.StartBatch(context.Background(), batch.ID); err != nil {
		t.Fatal(err)
	}
	route, err := svc.ResolveRoute("support-reply-prompt", "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if route.ServingModelID != "next-llm-2" || !route.Migrated {
		t.Fatalf("migrated route = %+v", route)
	}
	route, err = svc.ResolveRoute("image-safety-app", "req-2")
	if err != nil {
		t.Fatal(err)
	}
	if route.ServingModelID != "legacy-llm-1" || route.Migrated {
		t.Fatalf("unmigrated route = %+v", route)
	}

	if _, err := svc.PauseBatch(batch.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.VerifyBatch(context.Background(), batch.ID); err != nil {
		t.Fatal(err)
	}
	state := svc.State()
	batchState := findBatchForTest(t, state, batch.ID)
	if batchState.State != domain.BatchVerified {
		t.Fatalf("batch state = %q, want verified", batchState.State)
	}
	if _, err := svc.RollbackBatch(batch.ID); err != nil {
		t.Fatal(err)
	}
	state = svc.State()
	batchState = findBatchForTest(t, state, batch.ID)
	if batchState.State != domain.BatchRolledBack {
		t.Fatalf("batch state = %q, want rolled_back", batchState.State)
	}
	dependency := findDependencyForTest(t, state, "support-reply-prompt")
	if dependency.ModelID != "legacy-llm-1" || dependency.MigrationState != domain.MigrationUnmigrated {
		t.Fatalf("rollback dependency = %+v", dependency)
	}
	if len(state.SnapshotIndex) < 5 {
		t.Fatalf("snapshots = %d, want at least 5", len(state.SnapshotIndex))
	}
	assertBatchSnapshotHasOldValues(t, svc, state, batch.ID)
}

func TestUnknownCapabilityBlocksBatch(t *testing.T) {
	svc := testService(t)
	batch, err := svc.CreateBatch(BatchInput{
		Name:          "工具迁移",
		FromModelID:   "legacy-tool-1",
		ToModelID:     "next-agent-3",
		DependencyIDs: []string{"crm-tool"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.StartBatch(context.Background(), batch.ID)
	if err == nil {
		t.Fatal("unknown capability unexpectedly allowed")
	}
	if !strings.Contains(err.Error(), "未知能力不等于兼容") {
		t.Fatalf("error = %q", err)
	}
	state := svc.State()
	batchState := findBatchForTest(t, state, batch.ID)
	if batchState.State != domain.BatchDraft {
		t.Fatalf("batch state = %q, want draft", batchState.State)
	}
	dependency := findDependencyForTest(t, state, "crm-tool")
	if dependency.ModelID != "legacy-tool-1" {
		t.Fatalf("dependency moved despite blocked batch: %+v", dependency)
	}
}

func TestDecommissionRequiresVerifiedMigration(t *testing.T) {
	svc := testService(t)
	if _, err := svc.DecommissionModel(context.Background(), "legacy-llm-1"); err == nil {
		t.Fatal("model with unmigrated dependencies was decommissioned")
	}
	batch, err := svc.CreateBatch(BatchInput{
		Name:          "Embedding 迁移",
		FromModelID:   "legacy-embed-1",
		ToModelID:     "next-embed-2",
		DependencyIDs: []string{"product-search-app"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartBatch(context.Background(), batch.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DecommissionModel(context.Background(), "legacy-embed-1"); err == nil {
		t.Fatal("model was decommissioned before verification")
	}
	if _, err := svc.VerifyBatch(context.Background(), batch.ID); err != nil {
		t.Fatal(err)
	}
	model, err := svc.DecommissionModel(context.Background(), "legacy-embed-1")
	if err != nil {
		t.Fatal(err)
	}
	if model.Status != domain.ModelRetired {
		t.Fatalf("status = %q, want retired", model.Status)
	}
}

func TestGapSimulationCreatesJSONSnapshotWithOldValues(t *testing.T) {
	svc := testService(t)
	report, err := svc.SimulateGaps(context.Background(), "2027-03-01", "")
	if err != nil {
		t.Fatal(err)
	}
	if report.SnapshotID == "" {
		t.Fatal("missing snapshot id")
	}
	if report.Summary.UnknownCapability != 2 || report.Summary.MissingCapability != 1 {
		t.Fatalf("summary = %+v", report.Summary)
	}
	data, err := svc.SnapshotByID(report.SnapshotID)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Before struct {
			Dependencies []domain.Dependency `json:"dependencies"`
		} `json:"before"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, dependency := range payload.Before.Dependencies {
		if dependency.ID == "crm-tool" && dependency.ModelID == "legacy-tool-1" {
			found = true
		}
	}
	if !found {
		t.Fatal("gap snapshot does not retain old dependency values")
	}
}

func TestDecommissionRechecksTargetCapabilities(t *testing.T) {
	svc := testService(t)
	batch, err := svc.CreateBatch(BatchInput{
		Name:          "Embedding 迁移",
		FromModelID:   "legacy-embed-1",
		ToModelID:     "next-embed-2",
		DependencyIDs: []string{"product-search-app"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartBatch(context.Background(), batch.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.VerifyBatch(context.Background(), batch.ID); err != nil {
		t.Fatal(err)
	}
	fake := svc.prober.(*fakeProber)
	fake.models["next-embed-2"] = domain.ProbeResult{
		Status:       "ok",
		Capabilities: []string{"rerank"},
		Source:       "fake",
	}
	report, err := svc.GapReport(context.Background(), "2027-06-01", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range report.Items {
		if item.DependencyID == "product-search-app" && item.Status != domain.GapMissingCapability {
			t.Fatalf("migrated dependency gap = %+v, want missing_capability", item)
		}
	}
	if _, err := svc.DecommissionModel(context.Background(), "legacy-embed-1"); err == nil {
		t.Fatal("decommission succeeded after target capability regression")
	}
}

func TestCalendarCannotBypassDecommissionGate(t *testing.T) {
	svc := testService(t)
	retired := domain.ModelRetired
	if _, err := svc.UpdateModel("legacy-embed-1", ModelPatch{Status: &retired}); err == nil {
		t.Fatal("calendar edit bypassed decommission gate")
	}
}

func TestRollbackThenReverifyAllowsDecommission(t *testing.T) {
	svc := testService(t)
	input := BatchInput{
		Name:          "Embedding 迁移",
		FromModelID:   "legacy-embed-1",
		ToModelID:     "next-embed-2",
		DependencyIDs: []string{"product-search-app"},
	}
	first, err := svc.CreateBatch(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartBatch(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.VerifyBatch(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RollbackBatch(first.ID); err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateBatch(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartBatch(context.Background(), second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.VerifyBatch(context.Background(), second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DecommissionModel(context.Background(), "legacy-embed-1"); err != nil {
		t.Fatalf("decommission after rollback + reverify failed: %v", err)
	}
}

func findBatchForTest(t *testing.T, state domain.State, id string) domain.Batch {
	t.Helper()
	for _, batch := range state.Batches {
		if batch.ID == id {
			return batch
		}
	}
	t.Fatalf("batch %q not found", id)
	return domain.Batch{}
}

func findDependencyForTest(t *testing.T, state domain.State, id string) domain.Dependency {
	t.Helper()
	for _, dependency := range state.Dependencies {
		if dependency.ID == id {
			return dependency
		}
	}
	t.Fatalf("dependency %q not found", id)
	return domain.Dependency{}
}

func assertBatchSnapshotHasOldValues(t *testing.T, svc *Service, state domain.State, batchID string) {
	t.Helper()
	for _, ref := range state.SnapshotIndex {
		if ref.Kind != "migration_batch" || ref.Subject != batchID {
			continue
		}
		data, err := svc.SnapshotByID(ref.ID)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Before []domain.Dependency `json:"before"`
			After  domain.Batch        `json:"after"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Fatal(err)
		}
		if payload.After.State == domain.BatchDraft && len(payload.Before) == 2 {
			if payload.Before[0].ModelID != "legacy-llm-1" {
				t.Fatalf("create snapshot old model = %q", payload.Before[0].ModelID)
			}
			return
		}
	}
	t.Fatal("create batch snapshot with old values not found")
}
