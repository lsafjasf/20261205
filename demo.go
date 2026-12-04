package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"attachmentlifecycle/internal/lifecycle"
	"attachmentlifecycle/internal/model"
	"attachmentlifecycle/internal/web"
)

func runDemo(outDir string) error {
	storeDir := filepath.Join(outDir, "store")
	objectDir := filepath.Join(outDir, "objects")
	if err := os.RemoveAll(storeDir); err != nil {
		return err
	}
	if err := os.RemoveAll(objectDir); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	now := time.Date(2026, 12, 5, 9, 1, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	svc, err := buildServiceWithIDs(storeDir, objectDir, clock, func(prefix, seed string) string {
		sum := sha256.Sum256([]byte(seed))
		width := 24
		if prefix == "ref_" {
			width = 16
		}
		return prefix + hex.EncodeToString(sum[:])[:width]
	})
	if err != nil {
		return err
	}

	refID, err := demoReferenceFlow(svc, &now)
	if err != nil {
		return err
	}
	if err := demoParseFailure(svc, &now); err != nil {
		return err
	}
	if err := demoCancel(svc, &now); err != nil {
		return err
	}

	generatedAt := time.Date(2026, 12, 5, 9, 32, 0, 0, time.UTC)
	replay, err := svc.Replay(refID, generatedAt)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(replay, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(filepath.Join(outDir, "lifecycle-replay.json"), raw, 0o644); err != nil {
		return err
	}

	srv, err := web.New(svc)
	if err != nil {
		return err
	}
	var snapshot model.ReplayDoc
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return err
	}
	var page bytes.Buffer
	if err := srv.RenderReplay(&page, snapshot); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "lifecycle.html"), page.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("lifecycle demo written to %s\n", outDir)
	fmt.Printf("  %s\n", filepath.Join(outDir, "lifecycle.html"))
	fmt.Printf("  %s\n", filepath.Join(outDir, "lifecycle-replay.json"))
	fmt.Printf("  %s\n", storeDir)
	return nil
}

func demoReferenceFlow(svc *lifecycle.Service, now *time.Time) (string, error) {
	*now = time.Date(2026, 12, 5, 9, 1, 0, 0, time.UTC)
	att, _, err := svc.CreateUpload(lifecycle.CreateInput{
		OperationID: "demo-ref-main",
		Filename:    "research-notes.txt",
		ContentType: "text/plain",
		Size:        64,
	})
	if err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 3, 0, 0, time.UTC)
	if _, err := svc.CompleteUpload(att.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 5, 0, 0, time.UTC)
	if _, err := svc.ParseAttachment(att.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 7, 0, 0, time.UTC)
	if _, err := svc.IndexAttachment(att.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 8, 0, 0, time.UTC)
	taskRef, _, err := svc.AddReference(att.ID, "task", "task-42")
	if err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 10, 0, 0, time.UTC)
	answerRef, _, err := svc.AddReference(att.ID, "answer", "answer-77")
	if err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)
	if _, err := svc.QueueCleanup(att.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 13, 0, 0, time.UTC)
	if _, err := svc.ProcessCleanup(att.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 15, 0, 0, time.UTC)
	if _, err := svc.RemoveReference(att.ID, taskRef.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 16, 0, 0, time.UTC)
	if _, err := svc.RemoveReference(att.ID, answerRef.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 18, 0, 0, time.UTC)
	if _, err := svc.QueueCleanup(att.ID); err != nil {
		return "", err
	}
	*now = time.Date(2026, 12, 5, 9, 19, 0, 0, time.UTC)
	if _, err := svc.ProcessCleanup(att.ID); err != nil {
		return "", err
	}
	return att.ID, nil
}

func demoParseFailure(svc *lifecycle.Service, now *time.Time) error {
	*now = time.Date(2026, 12, 5, 9, 21, 0, 0, time.UTC)
	att, _, err := svc.CreateUpload(lifecycle.CreateInput{
		OperationID: "demo-broken",
		Filename:    "broken.pdf",
		ContentType: "application/pdf",
		Size:        10,
	})
	if err != nil {
		return err
	}
	*now = time.Date(2026, 12, 5, 9, 23, 0, 0, time.UTC)
	if _, err := svc.CompleteUpload(att.ID); err != nil {
		return err
	}
	*now = time.Date(2026, 12, 5, 9, 25, 0, 0, time.UTC)
	if _, err := svc.ParseAttachment(att.ID); err != nil {
		var failure *lifecycle.ParseFailure
		if !errors.As(err, &failure) {
			return err
		}
	}
	*now = time.Date(2026, 12, 5, 9, 26, 0, 0, time.UTC)
	_, err = svc.Cleanup(att.ID)
	return err
}

func demoCancel(svc *lifecycle.Service, now *time.Time) error {
	*now = time.Date(2026, 12, 5, 9, 28, 0, 0, time.UTC)
	att, _, err := svc.CreateUpload(lifecycle.CreateInput{
		OperationID: "demo-cancel",
		Filename:    "scratch.txt",
		ContentType: "text/plain",
		Size:        32,
	})
	if err != nil {
		return err
	}
	*now = time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	_, err = svc.CancelUpload(att.ID)
	return err
}
