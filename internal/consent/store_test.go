package consent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGrantAndRevokePersistSeparately(t *testing.T) {
	dir := t.TempDir()

	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	now := time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC)

	if store.IsGranted("data.contacts") {
		t.Fatal("fresh store must not grant anything")
	}
	if err := store.Grant("data.contacts", "explicit opt-in", now); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if !store.IsGranted("data.contacts") {
		t.Fatal("grant should be visible immediately")
	}
	if err := store.Revoke("data.contacts", "user disabled it", now.Add(time.Minute)); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if store.IsGranted("data.contacts") {
		t.Fatal("revocation must take effect immediately")
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	authPath := filepath.Join(dir, authFileName)
	if _, err := os.Stat(authPath); err != nil {
		t.Fatalf("authorization file missing: %v", err)
	}
	tutorialPath := filepath.Join(dir, "tutorial-state.json")
	if _, err := os.Stat(tutorialPath); !os.IsNotExist(err) {
		t.Fatalf("consent store must never create tutorial file, got err=%v", err)
	}

	reopened, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	if reopened.IsGranted("data.contacts") {
		t.Fatal("revoked decision must survive reload")
	}
	decision, ok := reopened.Decision("data.contacts")
	if !ok || decision.Granted || decision.Reason != "user disabled it" {
		t.Fatalf("unexpected reloaded decision: %+v ok=%v", decision, ok)
	}
}

func TestPerTargetDecisionsAreIndependent(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	now := time.Now()
	if err := store.Grant("model.summary", "", now); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if store.IsGranted("model.sentiment") {
		t.Fatal("one target grant must not imply another target")
	}
	if !store.IsGranted("model.summary") {
		t.Fatal("granted target must remain granted")
	}
}
