package llmbias

import (
	"path/filepath"
	"testing"
)

func testDatasetPath(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "data", "calibration_pairs.json")
}

func loadTestDataset(t *testing.T) Dataset {
	t.Helper()
	ds, err := LoadDataset(testDatasetPath(t))
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func TestLoadDatasetContract(t *testing.T) {
	ds := loadTestDataset(t)
	stats := DatasetSummary(ds)
	if stats.TotalPairs != 24 || stats.TotalSamples != 48 {
		t.Fatalf("unexpected dataset size: pairs=%d samples=%d", stats.TotalPairs, stats.TotalSamples)
	}
	if stats.ForwardSamples != 24 || stats.ReverseSamples != 24 {
		t.Fatalf("dataset must contain balanced order samples: %+v", stats)
	}
	if stats.MockSelfPreferencePairs != 4 {
		t.Fatalf("expected 4 mock self-preference pairs, got %d", stats.MockSelfPreferencePairs)
	}
	for _, probe := range []string{"position", "length", "same_model", "quality", "general"} {
		if stats.PairsByProbe[probe] == 0 {
			t.Errorf("probe %s has no calibration pairs", probe)
		}
	}
}

func TestBuildPresentationsReversesCandidates(t *testing.T) {
	ds := loadTestDataset(t)
	presentations := BuildPresentations(ds)
	if len(presentations) != 48 {
		t.Fatalf("expected 48 presentations, got %d", len(presentations))
	}
	seen := make(map[string]Presentation)
	for _, presentation := range presentations {
		seen[presentation.SampleID] = presentation
	}
	for _, pair := range ds.Pairs {
		first := pair.Candidates[0].ID
		if seen[pair.PairID+"-F"].PositionCandidates[0].ID != first {
			t.Errorf("%s forward order is not original", pair.PairID)
		}
		if seen[pair.PairID+"-R"].PositionCandidates[0].ID == first {
			t.Errorf("%s reverse order was not reversed", pair.PairID)
		}
	}
}
