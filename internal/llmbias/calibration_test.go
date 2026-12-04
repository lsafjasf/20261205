package llmbias

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"
)

func testClient(t *testing.T, ds Dataset) (*MockClient, func()) {
	t.Helper()
	server := httptest.NewServer(NewMockHandler(ds))
	client := NewMockClient(server.URL)
	return client, server.Close
}

func TestMockSelfPreferenceEndpoint(t *testing.T) {
	ds := loadTestDataset(t)
	client, closeServer := testClient(t, ds)
	defer closeServer()
	samples, err := client.SelfPreferenceSamples(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 4 {
		t.Fatalf("expected 4 mock self-preference samples, got %d", len(samples))
	}
	for _, sample := range samples {
		if sample.SameModelCandidateID == "" || sample.OtherCandidateID == "" {
			t.Errorf("incomplete self-preference sample: %+v", sample)
		}
	}
}

func TestCalibrationDetectsAndCorrectsAllBiases(t *testing.T) {
	ds := loadTestDataset(t)
	client, closeServer := testClient(t, ds)
	defer closeServer()

	evaluator := NewEvaluator(client, DefaultThresholds())
	evaluations, err := evaluator.Run(context.Background(), ds, RunOptions{Rounds: 1})
	if err != nil {
		t.Fatal(err)
	}
	last := evaluations[0]
	if last.Round.Score != 0.9167 {
		t.Fatalf("expected calibration score 0.9167, got %.4f", last.Round.Score)
	}
	if last.Round.RawAgreement != 0.25 {
		t.Fatalf("expected raw agreement 0.25, got %.4f", last.Round.RawAgreement)
	}
	if len(last.Pairs) != 24 || len(last.Samples) != 48 {
		t.Fatalf("unexpected evaluation size: pairs=%d samples=%d", len(last.Pairs), len(last.Samples))
	}
	records := detectBiases(last.Pairs, DefaultThresholds())
	if len(records) != 3 {
		t.Fatalf("expected 3 bias records, got %d", len(records))
	}
	for _, record := range records {
		if !record.Detected {
			t.Errorf("bias %s was not detected (value %.4f)", record.Type, record.Value)
		}
		if record.Value != 1 {
			t.Errorf("bias %s value should be 1.0, got %.4f", record.Type, record.Value)
		}
	}
}

func TestGateRequiresScoreStabilityAndRounds(t *testing.T) {
	thresholds := DefaultThresholds()
	blocked := buildGate(0.89, 1, 3, nil, thresholds, testNow())
	if blocked.Eligible || blocked.Decision != "BLOCKED" || blocked.ScoreReached {
		t.Fatalf("low score should block: %+v", blocked)
	}
	unstable := buildGate(0.92, 0.90, 3, nil, thresholds, testNow())
	if unstable.Eligible || unstable.StabilityReached {
		t.Fatalf("unstable score should block: %+v", unstable)
	}
	short := buildGate(0.92, 1, 2, nil, thresholds, testNow())
	if short.Eligible || short.RoundsReached {
		t.Fatalf("insufficient rounds should block: %+v", short)
	}
	allowed := buildGate(0.92, 1, 3, nil, thresholds, testNow())
	if !allowed.Eligible || allowed.Decision != "ALLOW" {
		t.Fatalf("gate should allow: %+v", allowed)
	}
}

func testNow() time.Time {
	return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
}
