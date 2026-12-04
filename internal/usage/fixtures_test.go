package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mustWriteJSON(t *testing.T, path string, value any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func testCaliber(version string, effectiveFrom time.Time) CaliberVersion {
	return CaliberVersion{
		Version:       version,
		Label:         version + " 计费口径",
		EffectiveFrom: effectiveFrom,
		Timezone:      "Asia/Shanghai",
		Currency:      "CNY",
		Rates: CaliberRates{
			CallMicros:       200,
			InputMicrosPerK:  1000,
			OutputMicrosPerK: 4000,
			CacheMicrosPerK:  500,
		},
		Rules: map[string]string{
			"calls": "汇总 calls 字段",
			"late":  "迟到数据生成补充版本",
		},
	}
}

func newFixtureStore(t *testing.T, now func() time.Time, usage, late []Event, calibers []CaliberVersion) *Store {
	t.Helper()
	root := t.TempDir()
	mustWriteJSON(t, filepath.Join(root, "usage_events.json"), EventsFile{
		Schema: "usage-events/v1",
		Source: "local-mock-upstream",
		Events: usage,
	})
	mustWriteJSON(t, filepath.Join(root, "late_events.json"), LateFile{
		Schema:      "usage-late-events/v1",
		Description: "test late batch",
		Events:      late,
	})
	mustWriteJSON(t, filepath.Join(root, "caliber_versions.json"), CaliberFile{
		Schema:   "usage-caliber-versions/v1",
		Versions: calibers,
	})
	if len(calibers) == 0 {
		calibers = []CaliberVersion{testCaliber("caliber-test", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))}
	}
	store, err := NewStoreWithClock(root, now)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fixedTime(value time.Time) func() time.Time {
	return func() time.Time { return value }
}
