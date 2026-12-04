package demo_test

import (
	"context"
	"path/filepath"
	"testing"

	"audit-export/internal/demo"
)

func TestRunEndToEndScenario(t *testing.T) {
	summary, err := demo.Run(context.Background(), demo.Options{
		DataDir:   filepath.Join(t.TempDir(), "audit"),
		ConfigDir: filepath.Join("..", "..", "configs"),
	})
	if err != nil {
		t.Fatalf("demo run failed: %v", err)
	}
	if summary.MockSamples != 3 {
		t.Fatalf("mock samples = %d want 3", summary.MockSamples)
	}
	if summary.InitialEvents != 17 || summary.InjectedEvents != 4 || summary.FinalEvents != 24 {
		t.Fatalf("event counts wrong: initial=%d injected=%d final=%d",
			summary.InitialEvents, summary.InjectedEvents, summary.FinalEvents)
	}
	if len(summary.Versions) != 3 {
		t.Fatalf("versions = %d want 3", len(summary.Versions))
	}
	v2 := summary.Versions[1]
	if v2.Mode != "incremental" || v2.Range.AfterSeq != 17 || v2.Range.ThroughSeq != 21 ||
		v2.Range.EventCount != 4 || v2.Range.BaseVersion != 1 {
		t.Fatalf("v2 range wrong: %+v", v2.Range)
	}
	if len(summary.Deletions) != 3 {
		t.Fatalf("deletions = %d want 3", len(summary.Deletions))
	}
	if summary.Verify == nil || !summary.Verify.OK {
		t.Fatalf("demo self-verification failed: %+v", summary.Verify)
	}
}
