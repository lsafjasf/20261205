package service

import (
	"errors"
	"testing"
	"time"

	"consentflow/internal/catalog"
	"consentflow/internal/consent"
	"consentflow/internal/tutorial"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	cat, err := catalog.Sample()
	if err != nil {
		t.Fatalf("sample catalog: %v", err)
	}
	grants, err := consent.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("consent store: %v", err)
	}
	t.Cleanup(func() { grants.Close() })

	progress, err := tutorial.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("tutorial store: %v", err)
	}
	t.Cleanup(func() { progress.Close() })

	svc := New(cat, grants, progress, t.TempDir())
	svc.Now = func() time.Time {
		return time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	}
	return svc
}

func TestTutorialCompletionIsNotConsent(t *testing.T) {
	svc := newTestService(t)
	const target = "data.contacts"

	if _, err := svc.ReadData(target); err == nil {
		t.Fatal("first request without grant must be denied")
	}

	if err := svc.RecordTutorialView("insight-briefing", "intro"); err != nil {
		t.Fatalf("record view: %v", err)
	}
	if err := svc.CompleteTutorial("insight-briefing"); err != nil {
		t.Fatalf("complete tutorial: %v", err)
	}

	_, err := svc.ReadData(target)
	var denied *DeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("expected DeniedError after tutorial, got %v", err)
	}
	if !denied.TutorialDone {
		t.Fatal("denial should acknowledge the tutorial was completed")
	}
}

func TestGrantThenRevokeAffectsNextRequestImmediately(t *testing.T) {
	svc := newTestService(t)
	const target = "model.sentiment"

	if err := svc.GrantTarget(target, "opt-in"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	result, err := svc.RunModel(target, "演示很顺利，结果稳定")
	if err != nil {
		t.Fatalf("model call after grant: %v", err)
	}
	if result.TargetID != target {
		t.Fatalf("unexpected target %q", result.TargetID)
	}

	if err := svc.RevokeTarget(target, "turned off"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := svc.RunModel(target, "演示很顺利"); err == nil {
		t.Fatal("request immediately after revoke must be denied")
	}
}

func TestIndividualGrantsDoNotBleedAcrossTargets(t *testing.T) {
	svc := newTestService(t)

	if err := svc.GrantTarget("data.contacts", ""); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if _, err := svc.ReadData("data.notes"); err == nil {
		t.Fatal("granting contacts must not authorize notes")
	}
	if _, err := svc.RunAction("action.export"); err == nil {
		t.Fatal("data grant must not authorize an irreversible action")
	}

	if err := svc.GrantTarget("action.export", ""); err != nil {
		t.Fatalf("grant action: %v", err)
	}
	if _, err := svc.RunAction("action.export"); err != nil {
		t.Fatalf("export after explicit grant: %v", err)
	}
}

func TestUnknownTargetsAndFeaturesAreValidationErrors(t *testing.T) {
	svc := newTestService(t)

	if _, err := svc.ReadData("does.not.exist"); err == nil {
		t.Fatal("unknown target should fail validation")
	}
	if err := svc.CompleteTutorial("missing-feature"); err == nil {
		t.Fatal("unknown feature should fail validation")
	}
}

func TestExplainFeatureKeepsStatesSeparate(t *testing.T) {
	svc := newTestService(t)

	if err := svc.CompleteTutorial("insight-briefing"); err != nil {
		t.Fatalf("complete tutorial: %v", err)
	}
	if err := svc.GrantTarget("model.summary", ""); err != nil {
		t.Fatalf("grant: %v", err)
	}

	explanation, err := svc.ExplainFeature("insight-briefing")
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	if !explanation.Tutorial.Completed {
		t.Fatal("tutorial should show completed")
	}
	var grantedCount, decidedCount int
	for _, status := range explanation.Targets {
		if status.Decided {
			decidedCount++
		}
		if status.Granted {
			grantedCount++
			if status.ID != "model.summary" {
				t.Fatalf("only model.summary should be granted, got %q", status.ID)
			}
		}
		if status.TutorialDone && !status.Granted && status.ID != "model.summary" {
			// Tutorial flag is display-only: other targets stay ungranted.
		}
	}
	if grantedCount != 1 || decidedCount != 1 {
		t.Fatalf("expected exactly one grant/decision, got grants=%d decisions=%d",
			grantedCount, decidedCount)
	}
}
