package session

import (
	"testing"
	"time"
)

func testTime() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }

func baseSession() *Session {
	return &Session{
		ID:           "s1",
		ModelVersion: "v1",
		Messages: []Message{{
			ID:   "m1",
			Role: "user",
			Paragraphs: []Paragraph{
				{ID: "p1", Text: "base text", UpdatedAt: testTime()},
				{ID: "p2", Text: "shared text", UpdatedAt: testTime()},
			},
			UpdatedAt: testTime(),
		}},
		Attachments: []AttachmentRef{{ID: "a1", Name: "f", StorageURI: "uri-1", UpdatedAt: testTime()}},
		ToolSteps: []ToolStep{{
			ID: "t1", Tool: "tool", Status: "running", UpdatedAt: testTime(),
			Effects: []SideEffect{{ID: "e1", Kind: "k", Fingerprint: "fp-1"}},
		}},
	}
}

func TestMergeParagraphConflictKeepsBothValuesAsConflict(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()

	local.Messages[0].Paragraphs[0].Text = "local edit"
	remote.Messages[0].Paragraphs[0].Text = "remote edit"

	merged, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})

	var paragraphConflicts []Conflict
	for _, c := range conflicts {
		if c.Kind == ConflictParagraph {
			paragraphConflicts = append(paragraphConflicts, c)
		}
	}
	if len(paragraphConflicts) != 1 {
		t.Fatalf("expected 1 paragraph conflict, got %d", len(paragraphConflicts))
	}
	c := paragraphConflicts[0]
	if c.Resolution != ResolutionUnresolved {
		t.Fatalf("conflict must start unresolved, got %s", c.Resolution)
	}
	if c.LocalValue != "text:local edit" || c.RemoteValue != "text:remote edit" || c.BaseValue != "text:base text" {
		t.Fatalf("unexpected conflict values: %+v", c)
	}
	if merged.Messages[0].Paragraphs[0].Text != "local edit" {
		t.Fatalf("provisional value should keep local edit, got %q", merged.Messages[0].Paragraphs[0].Text)
	}
}

func TestMergeParagraphOneSidedEditAppliesCleanly(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()

	remote.Messages[0].Paragraphs[0].Text = "remote only edit"

	merged, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})
	if len(conflicts) != 0 {
		t.Fatalf("expected no conflict, got %+v", conflicts)
	}
	if merged.Messages[0].Paragraphs[0].Text != "remote only edit" {
		t.Fatalf("remote-only edit should apply, got %q", merged.Messages[0].Paragraphs[0].Text)
	}
}

func TestMergeAppendsNewParagraphsFromBothDevices(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()
	local.Messages[0].Paragraphs = append(local.Messages[0].Paragraphs, Paragraph{ID: "p3", Text: "local new", UpdatedAt: testTime()})
	remote.Messages[0].Paragraphs = append(remote.Messages[0].Paragraphs, Paragraph{ID: "p4", Text: "remote new", UpdatedAt: testTime()})

	merged, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %+v", conflicts)
	}
	if len(merged.Messages[0].Paragraphs) != 4 {
		t.Fatalf("expected 4 paragraphs after union, got %d", len(merged.Messages[0].Paragraphs))
	}
}

func TestMergeToolStatusConflictAndSideEffectUnion(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()

	local.ToolSteps[0].Status = "completed"
	remote.ToolSteps[0].Status = "failed"
	local.ToolSteps[0].Effects = append(local.ToolSteps[0].Effects, SideEffect{ID: "e2", Kind: "k2", Fingerprint: "fp-2"})
	remote.ToolSteps[0].Effects = append(remote.ToolSteps[0].Effects, SideEffect{ID: "e3", Kind: "k3", Fingerprint: "fp-3"})

	merged, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})

	foundStatus := false
	for _, c := range conflicts {
		if c.Kind == ConflictToolStatus {
			foundStatus = true
			if c.BaseValue != "running" || c.LocalValue != "completed" || c.RemoteValue != "failed" {
				t.Fatalf("unexpected tool status conflict: %+v", c)
			}
		}
	}
	if !foundStatus {
		t.Fatal("expected tool status conflict")
	}
	if merged.ToolSteps[0].Status != "completed" {
		t.Fatalf("provisional status should keep local completed, got %s", merged.ToolSteps[0].Status)
	}
	if len(merged.ToolSteps[0].Effects) != 3 {
		t.Fatalf("expected union of 3 side effects, got %d", len(merged.ToolSteps[0].Effects))
	}
}

func TestMergeDuplicateSideEffectFingerprintIsDeduplicated(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()

	remote.ToolSteps[0].Effects = []SideEffect{{ID: "e1", Kind: "k", Fingerprint: "fp-1"}, {ID: "e2", Kind: "k2", Fingerprint: "fp-2"}}
	local.ToolSteps[0].Effects = []SideEffect{{ID: "e1", Kind: "k", Fingerprint: "fp-1"}, {ID: "e2", Kind: "k2", Fingerprint: "fp-2"}}

	merged, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})
	if len(conflicts) != 0 {
		t.Fatalf("identical effects must not conflict: %+v", conflicts)
	}
	if len(merged.ToolSteps[0].Effects) != 2 {
		t.Fatalf("expected 2 deduplicated effects, got %d", len(merged.ToolSteps[0].Effects))
	}
}

func TestMergeSameEffectIDDifferentFingerprintConflicts(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()

	local.ToolSteps[0].Effects = []SideEffect{{ID: "e2", Kind: "k2", Fingerprint: "fp-local"}}
	remote.ToolSteps[0].Effects = []SideEffect{{ID: "e2", Kind: "k2", Fingerprint: "fp-remote"}}

	_, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})

	found := false
	for _, c := range conflicts {
		if c.Kind == ConflictToolEffect && c.EntityPath == "tool/t1/effect/e2" {
			found = true
			if c.LocalValue != "fp-local" || c.RemoteValue != "fp-remote" {
				t.Fatalf("unexpected effect conflict: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("expected tool effect fingerprint conflict")
	}
}

func TestMergeModelVersionConflict(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()
	local.ModelVersion = "v2"
	remote.ModelVersion = "v3"

	merged, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})

	var modelConflicts []Conflict
	for _, c := range conflicts {
		if c.Kind == ConflictModelVersion {
			modelConflicts = append(modelConflicts, c)
		}
	}
	if len(modelConflicts) != 1 {
		t.Fatalf("expected 1 model version conflict, got %d", len(modelConflicts))
	}
	if merged.ModelVersion != "v2" {
		t.Fatalf("provisional model version should keep local v2, got %s", merged.ModelVersion)
	}
}

func TestMergeAttachmentUnionAndConflict(t *testing.T) {
	base := baseSession()
	local := baseSession()
	remote := baseSession()

	local.Attachments = append(local.Attachments, AttachmentRef{ID: "a2", StorageURI: "uri-local", UpdatedAt: testTime()})
	remote.Attachments = append(remote.Attachments, AttachmentRef{ID: "a2", StorageURI: "uri-remote", UpdatedAt: testTime()})

	merged, conflicts := Merge(MergeInput{Base: base, Local: local, Remote: remote, DeviceID: "d1", Now: testTime()})

	found := false
	for _, c := range conflicts {
		if c.Kind == ConflictAttachment && c.EntityPath == "attachment/a2" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected attachment conflict for a2")
	}
	if len(merged.Attachments) != 2 {
		t.Fatalf("expected union of 2 attachment refs, got %d", len(merged.Attachments))
	}
}

func TestConflictIDIsDeterministic(t *testing.T) {
	id1 := conflictID("s1", ConflictParagraph, "path", "a", "b")
	id2 := conflictID("s1", ConflictParagraph, "path", "a", "b")
	if id1 != id2 {
		t.Fatalf("conflict id must be deterministic: %s != %s", id1, id2)
	}
}
