package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"secfeed/internal/model"
)

func sampleEvent(id string) model.Event {
	return model.Event{
		EventID:       id,
		CorrelationID: "INC-T1",
		Type:          model.TypePrompt,
		Timestamp:     time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
		Actor:         "analyst-1",
		Payload:       map[string]any{"text": "hello"},
		Version:       1,
		Status:        model.StatusActive,
		Source:        model.SourceIngest,
		CreatedAt:     time.Now().UTC(),
	}
}

func TestAppendAndReload(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ev := sampleEvent("EVT-1")
	if err := s.AppendEvent(ev); err != nil {
		t.Fatal(err)
	}

	// 同 ID 再次写入必须被拒绝，原记录不被覆盖。
	dup := ev
	dup.Payload = map[string]any{"text": "tampered"}
	if err := s.AppendEvent(dup); err == nil {
		t.Fatal("重复事件 ID 必须拒绝写入")
	}
	got, _ := s.GetEvent("EVT-1")
	if got.Payload["text"] != "hello" {
		t.Fatalf("原事件被覆盖: %#v", got.Payload)
	}

	// 重新打开目录，数据应从 JSON 文件恢复。
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got2, err := s2.GetEvent("EVT-1")
	if err != nil || got2.Payload["text"] != "hello" {
		t.Fatalf("重载后数据不一致: %v %#v", err, got2)
	}
}

func TestRevokeKeepsVersion(t *testing.T) {
	s, _ := Open(t.TempDir())
	ev := sampleEvent("EVT-R")
	_ = s.AppendEvent(ev)

	updated, rec, err := s.RevokeEvent("EVT-R", "soc", "误报", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != model.StatusRevoked || updated.Version != 2 {
		t.Fatalf("撤销后状态/版本不符: %+v", updated)
	}
	if rec.Action != model.ActionRevoke || rec.Snapshot == nil ||
		rec.Snapshot.Status != model.StatusActive {
		t.Fatalf("版本留痕必须保留撤销前快照: %+v", rec)
	}
	if len(s.Versions()) != 1 {
		t.Fatalf("应保留 1 条版本记录")
	}
}

func TestEvidenceIsImmutable(t *testing.T) {
	s, _ := Open(t.TempDir())
	ev := sampleEvent("EVT-E")
	_ = s.AppendEvent(ev)

	evidence, err := s.ConfirmEvidence("EVT-E", "lead-analyst", "确认注入攻击", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if !evidence.Verified || evidence.Checksum == "" {
		t.Fatalf("证据确认后应带有效校验和: %+v", evidence)
	}

	// 已确认攻击证据不可撤销。
	if _, _, err := s.RevokeEvent("EVT-E", "soc", "尝试撤销", time.Now().UTC()); !errors.Is(err, ErrEvidenceImmutable) {
		t.Fatalf("预期 ErrEvidenceImmutable，实际 %v", err)
	}
	got, _ := s.GetEvent("EVT-E")
	if got.Status != model.StatusActive {
		t.Fatalf("证据事件状态不得改变: %+v", got)
	}

	// 重复确认幂等且不产生第二条证据。
	again, _ := s.ConfirmEvidence("EVT-E", "lead-analyst", "确认注入攻击", time.Now().UTC())
	if again.EvidenceID != evidence.EvidenceID || len(s.Evidence()) != 1 {
		t.Fatal("重复确认应幂等")
	}
}

func TestChecksumDetectsTamper(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	_ = s.AppendEvent(sampleEvent("EVT-T"))
	evidence, _ := s.ConfirmEvidence("EVT-T", "soc", "原因", time.Now().UTC())

	// 直接篡改 evidence.json，重载后 Verified 必须变为 false。
	path := filepath.Join(dir, evidenceFile)
	e := evidence
	e.EventSnapshot.Payload = map[string]any{"text": "forged"}
	e.Verified = false
	forged, _ := json.MarshalIndent([]model.Evidence{e}, "", "  ")
	if err := os.WriteFile(path, forged, 0o600); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := s2.Evidence()
	if len(reloaded) != 1 || reloaded[0].Verified {
		t.Fatalf("被篡改的证据必须校验失败: %+v", reloaded)
	}
}

func TestNotFound(t *testing.T) {
	s, _ := Open(t.TempDir())
	if _, err := s.GetEvent("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("预期 ErrNotFound，实际 %v", err)
	}
	if _, err := s.ConfirmEvidence("missing", "x", "y", time.Now().UTC()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("预期 ErrNotFound，实际 %v", err)
	}
}
