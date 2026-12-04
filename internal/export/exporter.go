// Package export builds redacted session export bundles. If the session
// changes while an export runs, a new snapshot is generated so the
// output always reflects a consistent point-in-time view.
package export

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"sessionexport/internal/mockserver"
	"sessionexport/internal/redact"
	"sessionexport/internal/session"
)

// Bundle is one exported snapshot of a session.
type Bundle struct {
	ExportedAt     time.Time                  `json:"exported_at"`
	SnapshotSeq    int                        `json:"snapshot_seq"`
	StoreVersion   uint64                     `json:"store_version"`
	RedactionLevel redact.Level               `json:"redaction_level"`
	Session        session.Session            `json:"session"`
	ModelVersions  []session.ModelVersion     `json:"model_versions"`
	HumanEdits     []session.HumanEditSummary `json:"human_edit_summaries"`
}

// Result summarizes one export run.
type Result struct {
	Files        []string // snapshot files written, in order
	FinalVersion uint64
}

const maxSnapshots = 8

// Run exports the session held by store into outDir. Model versions are
// fetched from the local mock at mockURL. Human edit summaries are read
// from editsPath (a JSON file). If the store version changes while a
// snapshot is being written, another snapshot is generated. The optional
// afterSnapshot hooks fire once each: hook i runs right after snapshot
// i+1 is taken (used by tests and the demo to simulate concurrent
// session changes).
func Run(store *session.Store, mockURL string, level redact.Level,
	editsPath, outDir string, afterSnapshot ...func()) (*Result, error) {

	if !mockserver.IsMockURL(mockURL) {
		return nil, fmt.Errorf("model versions must come from a local mock, got %q", mockURL)
	}
	edits, err := LoadHumanEdits(editsPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}

	res := &Result{}
	for seq := 1; seq <= maxSnapshots; seq++ {
		snap, version := store.Snapshot()
		if seq-1 < len(afterSnapshot) {
			afterSnapshot[seq-1]()
		}

		models, err := fetchModelVersions(mockURL, referencedModelIDs(snap))
		if err != nil {
			return res, fmt.Errorf("fetch model versions: %w", err)
		}

		bundle := Bundle{
			ExportedAt:     time.Now().UTC(),
			SnapshotSeq:    seq,
			StoreVersion:   version,
			RedactionLevel: level,
			Session:        redact.Session(snap, level),
			ModelVersions:  redact.ModelVersions(models, level),
			HumanEdits:     redact.HumanEdits(edits, level),
		}
		path := filepath.Join(outDir, fmt.Sprintf("snapshot-%d.json", seq))
		if err := writeJSONFile(path, bundle); err != nil {
			return res, err
		}
		res.Files = append(res.Files, path)
		res.FinalVersion = version

		if store.Version() == version {
			return res, nil // stable: nothing changed during this snapshot
		}
		// The session changed mid-export: loop and emit a fresh snapshot.
	}
	return res, fmt.Errorf("session kept changing after %d snapshots", maxSnapshots)
}

// LoadHumanEdits reads human edit summaries from their JSON file.
func LoadHumanEdits(path string) ([]session.HumanEditSummary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read human edit summaries: %w", err)
	}
	var edits []session.HumanEditSummary
	if err := json.Unmarshal(data, &edits); err != nil {
		return nil, fmt.Errorf("parse human edit summaries: %w", err)
	}
	return edits, nil
}

// LoadSession reads a session seed JSON file.
func LoadSession(path string) (session.Session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return session.Session{}, fmt.Errorf("read session: %w", err)
	}
	var s session.Session
	if err := json.Unmarshal(data, &s); err != nil {
		return session.Session{}, fmt.Errorf("parse session: %w", err)
	}
	return s, nil
}

func referencedModelIDs(s session.Session) []string {
	seen := map[string]bool{}
	var ids []string
	for _, m := range s.Messages {
		if m.ModelVersionID != "" && !seen[m.ModelVersionID] {
			seen[m.ModelVersionID] = true
			ids = append(ids, m.ModelVersionID)
		}
	}
	sort.Strings(ids)
	return ids
}

func fetchModelVersions(mockURL string, ids []string) ([]session.ModelVersion, error) {
	out := make([]session.ModelVersion, 0, len(ids))
	for _, id := range ids {
		resp, err := http.Get(mockURL + "/v1/models/" + id)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("mock returned %s for model %s", resp.Status, id)
		}
		var mv session.ModelVersion
		err = json.NewDecoder(resp.Body).Decode(&mv)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, mv)
	}
	return out, nil
}

func writeJSONFile(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
