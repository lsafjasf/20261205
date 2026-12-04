package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"retention-sim/internal/retention"
	"retention-sim/internal/store"
)

func TestCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	schedulePath := filepath.Join(dir, "schedule.json")
	pagePath := filepath.Join(dir, "policy-page.html")
	changePath := filepath.Join(dir, "change.json")
	rollbackPath := filepath.Join(dir, "rollback.json")
	purgePath := filepath.Join(dir, "purge.json")
	now := "2026-12-05T12:00:00Z"

	if err := run([]string{"init", "--state", statePath, "--seed", "2026-12-05T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	mockPath := filepath.Join(dir, "mock.json")
	if err := run([]string{"mock", "--out", mockPath, "--seed", "2026-12-05T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mockPath); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{
		"preview", "--state", statePath, "--now", now, "--out", schedulePath, "--page", pagePath,
	}); err != nil {
		t.Fatal(err)
	}
	standalonePage := filepath.Join(dir, "standalone-page.html")
	if err := run([]string{
		"page", "--state", statePath, "--now", now, "--out", standalonePage,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(standalonePage); err != nil {
		t.Fatal(err)
	}
	var preview retention.PreviewReport
	readJSONInto(t, schedulePath, &preview)
	if preview.Summary.Total != 72 || preview.Summary.Purged != 0 {
		t.Fatalf("initial preview counts = %+v", preview.Summary)
	}

	patchPath := filepath.Join(dir, "patch.json")
	patch := `{"reason":"shorten selected user prompt retention","users":{"u-1002":{"prompt":"6h"}}}`
	if err := os.WriteFile(patchPath, []byte(patch), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{
		"apply", "--state", statePath, "--now", now, "--policy", patchPath, "--out", changePath,
	}); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{
		"purge", "--state", statePath, "--now", now, "--out", purgePath,
		"--execute", "--force", "--user", "u-1002", "--kind", "prompt",
	}); err != nil {
		t.Fatal(err)
	}
	var purgeReport retention.PurgeScopeReport
	readJSONInto(t, purgePath, &purgeReport)
	if !purgeReport.Executed || purgeReport.Summary.Total != 4 {
		t.Fatalf("purge scope = executed:%v total:%d", purgeReport.Executed, purgeReport.Summary.Total)
	}

	if err := run([]string{
		"rollback", "--state", statePath, "--now", now, "--revision", "1", "--out", rollbackPath,
	}); err != nil {
		t.Fatal(err)
	}
	var rollbackReport retention.ChangeReport
	readJSONInto(t, rollbackPath, &rollbackReport)
	if len(rollbackReport.Immutable) != 4 || rollbackReport.Summary.ImmutablePurged != 4 {
		t.Fatalf("immutable report = len:%d summary:%+v", len(rollbackReport.Immutable), rollbackReport.Summary)
	}
	for _, immutable := range rollbackReport.Immutable {
		if immutable.Restored {
			t.Fatalf("artifact %s was restored by rollback", immutable.ID)
		}
	}

	if err := run([]string{
		"preview", "--state", statePath, "--now", now, "--out", schedulePath, "--page", pagePath,
	}); err != nil {
		t.Fatal(err)
	}
	readJSONInto(t, schedulePath, &preview)
	if preview.Summary.Purged != 4 {
		t.Fatalf("preview after rollback purged = %d, want 4", preview.Summary.Purged)
	}
	state, err := store.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if state.Policy.Revision != 3 || len(state.PurgeLedger) != 4 {
		t.Fatalf("state revisions/ledger = %d/%d", state.Policy.Revision, len(state.PurgeLedger))
	}
	html, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "已清除") {
		t.Fatal("generated page does not show purged state")
	}
	if !strings.Contains(string(html), "回滚到修订 R1") {
		t.Fatal("generated page does not show policy revision history")
	}
}

func readJSONInto(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}
