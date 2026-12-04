package export_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
	"audit-export/internal/delete"
	"audit-export/internal/export"
	"audit-export/internal/mask"
	"audit-export/internal/mockdata"
	"audit-export/internal/policy"
	"audit-export/internal/store"
	"audit-export/internal/verify"
)

func newTestCreator(t *testing.T) (*export.Creator, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(mockdata.SeedEvents()); err != nil {
		t.Fatal(err)
	}
	ledger, err := export.OpenLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	creator := export.NewCreator(dir, st, mask.New(mask.DefaultPolicy()), ledger)
	creator.PolicyFile = "configs/masking_policy.json"
	creator.Provider = mockdata.LocalProvider{}
	return creator, st, dir
}

func TestFullExportAggregatesAndPersistsManifest(t *testing.T) {
	ctx := context.Background()
	creator, _, dir := newTestCreator(t)
	receipt, bundle, err := creator.Create(ctx, export.CreateRequest{
		Mode: "full", Actor: audit.ActorRef{ID: "tester", Role: "admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.ExportID != "export-v1" {
		t.Fatalf("unexpected receipt identity: %+v", receipt)
	}
	if receipt.Range.ThroughSeq != 17 || receipt.Range.EventCount != 17 {
		t.Fatalf("v1 range wrong: %+v", receipt.Range)
	}
	if len(bundle.Chains) != 4 || bundle.Stats.AnomalousChains != 3 {
		t.Fatalf("bundle chains=%d anomalous=%d", len(bundle.Chains), bundle.Stats.AnomalousChains)
	}
	for _, rel := range []string{receipt.Files.Bundle, receipt.Files.Manifest, receipt.Files.Receipt} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("artifact %s missing: %v", rel, err)
		}
	}
	var manifest audit.Manifest
	if err := atomicx.ReadJSON(filepath.Join(dir, receipt.Files.Manifest), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.IncrementalRange.ThroughSeq != 17 {
		t.Fatal("manifest range not persisted")
	}
	if len(manifest.Masking.MaskedFieldNames) != 10 || manifest.Masking.MaskedOccurrences != 52 {
		t.Fatalf("manifest masking wrong: fields=%d occurrences=%d",
			len(manifest.Masking.MaskedFieldNames), manifest.Masking.MaskedOccurrences)
	}
	if manifest.BundleSHA256 != receipt.BundleSHA256 {
		t.Fatal("manifest/receipt bundle hash mismatch")
	}

	// The shared api_key hash must link all four seed chains.
	var apiGroup *audit.CorrelationKey
	for i := range bundle.Masking.CorrelationKeys {
		if bundle.Masking.CorrelationKeys[i].Field == "api_key" {
			apiGroup = &bundle.Masking.CorrelationKeys[i]
		}
	}
	if apiGroup == nil || len(apiGroup.Occurrences) != 8 {
		t.Fatalf("api_key correlation group wrong: %+v", apiGroup)
	}
	chains := map[string]bool{}
	for _, ref := range apiGroup.Occurrences {
		chains[ref.TraceID] = true
	}
	if len(chains) != 4 {
		t.Fatalf("api_key should correlate 4 chains, got %v", chains)
	}
}

func TestIncrementalVersionCapturesEventsArrivingDuringExport(t *testing.T) {
	ctx := context.Background()
	creator, st, _ := newTestCreator(t)

	// Hook runs after the v1 watermark snapshot: new events arrive mid-export.
	creator.Hooks.AfterWatermark = func(audit.Watermark) {
		for _, ev := range mockdata.IncrementalChain() {
			if _, err := st.Append(ev); err != nil {
				t.Fatalf("hook append: %v", err)
			}
		}
	}
	r1, _, err := creator.Create(ctx, export.CreateRequest{
		Mode: "full", Actor: audit.ActorRef{ID: "t", Role: "admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r1.Range.ThroughSeq != 17 {
		t.Fatalf("v1 must snapshot before injected events, through=%d", r1.Range.ThroughSeq)
	}

	creator.Hooks = export.Hooks{}
	r2, b2, err := creator.Create(ctx, export.CreateRequest{
		Mode:         "incremental",
		BaseExportID: r1.ExportID,
		Actor:        audit.ActorRef{ID: "t", Role: "auditor"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Version != 2 || r2.Range.BaseVersion != 1 || r2.Range.BaseExportID != r1.ExportID {
		t.Fatalf("v2 identity/base wrong: %+v", r2)
	}
	if r2.Range.AfterSeq != 17 || r2.Range.ThroughSeq != 21 || r2.Range.EventCount != 4 {
		t.Fatalf("v2 incremental range wrong: %+v", r2.Range)
	}
	if len(b2.Chains) != 1 || b2.Chains[0].TraceID != "chain-req-1005" {
		t.Fatalf("v2 should contain only the new chain, got %d chains", len(b2.Chains))
	}
	// The incremental export's api_key hash equals v1's hash (stable correlation).
	var v2Key string
	for _, g := range b2.Masking.CorrelationKeys {
		if g.Field == "api_key" {
			v2Key = g.Hash
		}
	}
	var v1Key string
	for _, g := range r1.Masking.CorrelationKeys {
		if g.Field == "api_key" {
			v1Key = g.Hash
		}
	}
	if v2Key == "" || v2Key != v1Key {
		t.Fatalf("cross-version hash correlation broken: v1=%s v2=%s", v1Key, v2Key)
	}
}

func TestIncrementalWithoutBaseFails(t *testing.T) {
	creator, _, _ := newTestCreator(t)
	_, _, err := creator.Create(context.Background(), export.CreateRequest{Mode: "incremental"})
	if !errors.Is(err, export.ErrNoBase) {
		t.Fatalf("expected ErrNoBase, got %v", err)
	}
}

func TestPostDeletionFullExportReflectsScrubbedFieldsAndVerifyPasses(t *testing.T) {
	ctx := context.Background()
	creator, st, dir := newTestCreator(t)
	r1, _, err := creator.Create(ctx, export.CreateRequest{
		Mode: "full", Actor: audit.ActorRef{ID: "admin", Role: "admin"},
	})
	if err != nil {
		t.Fatal(err)
	}

	deleter := delete.New(st, policy.DefaultDeletionConfig())
	rec, err := deleter.Delete(audit.DeletionRequest{
		RequestID: "del-test-1",
		Target:    audit.DeletionTarget{Type: "chain", ID: "chain-req-1004"},
		Fields:    []string{"payload.prompt", "actor.email"},
	}, policy.Principal{ID: "admin", Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if rec.EventsAffected != 4 {
		t.Fatalf("deletion affected=%d want 4", rec.EventsAffected)
	}

	r3, b3, err := creator.Create(ctx, export.CreateRequest{
		Mode: "full", Actor: audit.ActorRef{ID: "admin", Role: "admin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = r3

	for _, ch := range b3.Chains {
		if ch.TraceID != "chain-req-1004" {
			continue
		}
		for _, ev := range ch.Events {
			if ev.Actor.Email != nil {
				t.Fatalf("chain-1004 email should be gone in new export, event %s", ev.EventID)
			}
			if ev.Payload != nil {
				if _, ok := ev.Payload["prompt"]; ok {
					t.Fatalf("chain-1004 prompt should be gone in new export, event %s", ev.EventID)
				}
			}
		}
	}

	// The immutable v1 receipt bundle still carries masked values.
	v1Bundle, err := creator.LoadBundle(r1.ExportID)
	if err != nil {
		t.Fatal(err)
	}
	foundMaskedEmail := false
	for _, ch := range v1Bundle.Chains {
		if ch.TraceID != "chain-req-1004" {
			continue
		}
		for _, ev := range ch.Events {
			if ev.Actor.Email != nil {
				foundMaskedEmail = true
			}
		}
	}
	if !foundMaskedEmail {
		t.Fatal("v1 receipt should retain masked email correlation")
	}

	report, err := verify.Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK {
		for _, c := range report.Checks {
			if !c.OK {
				t.Errorf("verify failed: %s — %s", c.Name, c.Detail)
			}
		}
	}
}
