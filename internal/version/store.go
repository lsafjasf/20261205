package version

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"paragraphmerge/internal/content"
	"paragraphmerge/internal/merge"
	"paragraphmerge/internal/source"
)

// Store writes versions and rollback records as JSON files.
type Store struct {
	root string
}

const (
	versionsDir = "versions"
	rollbackDir = "rollbacks"
	latestFile  = "latest.json"
)

// NewStore opens (creating on first use) a JSON-file store beneath root.
func NewStore(root string) (*Store, error) {
	for _, dir := range []string{root, filepath.Join(root, versionsDir), filepath.Join(root, rollbackDir)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("version store: create %s: %w", dir, err)
		}
	}
	return &Store{root: root}, nil
}

// SaveMerge turns a merge.Result into a new immutable version file and
// updates the latest-version pointer. The merge owner is recorded.
func (s *Store) SaveMerge(result *merge.Result, owner, note string) (*Version, error) {
	parentID := s.latestVersionID()
	snapshot := &Version{
		VersionID:   newID("ver"),
		DocumentID:  result.DocumentID,
		BaseID:      result.BaseID,
		ParentID:    parentID,
		Owner:       owner,
		CreatedAt:   time.Now().UTC(),
		Note:        note,
		Paragraphs:  cloneParagraphs(result.Paragraphs),
		ConflictIDs: append([]string(nil), result.ConflictIDs...),
		SourcePages: snapshotPages(result.SourcePages),
	}
	if err := s.writeJSON(filepath.Join(versionsDir, snapshot.VersionID+".json"), snapshot); err != nil {
		return nil, err
	}
	if err := s.writeJSON(latestFile, map[string]string{"version_id": snapshot.VersionID}); err != nil {
		return nil, err
	}
	return snapshot, nil
}

// LoadVersion reads one version JSON file.
func (s *Store) LoadVersion(versionID string) (*Version, error) {
	path := filepath.Join(s.root, versionsDir, versionID+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("version store: load %s: %w", versionID, err)
	}
	var snapshot Version
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, fmt.Errorf("version store: decode %s: %w", versionID, err)
	}
	return &snapshot, nil
}

// Latest loads the most recently saved version.
func (s *Store) Latest() (*Version, error) {
	id := s.latestVersionID()
	if id == "" {
		return nil, fmt.Errorf("version store: no versions saved yet")
	}
	return s.LoadVersion(id)
}

// ListVersions returns saved versions oldest first.
func (s *Store) ListVersions() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, versionsDir))
	if err != nil {
		return nil, fmt.Errorf("version store: list versions: %w", err)
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		ids = append(ids, entry.Name()[:len(entry.Name())-len(".json")])
	}
	sort.Strings(ids)
	return ids, nil
}

// RollbackParagraph reverts a single paragraph in fromVersion to its state
// in targetVersion, writes the result as a NEW version, and appends a JSON
// rollback record. All other paragraphs stay untouched.
func (s *Store) RollbackParagraph(fromVersionID, targetVersionID, paragraphID, owner, reason string) (*Version, *Rollback, error) {
	from, err := s.LoadVersion(fromVersionID)
	if err != nil {
		return nil, nil, err
	}
	target, err := s.LoadVersion(targetVersionID)
	if err != nil {
		return nil, nil, err
	}

	targetParagraph, ok := findParagraph(target, paragraphID)
	if !ok {
		return nil, nil, fmt.Errorf("version store: paragraph %s absent in %s", paragraphID, targetVersionID)
	}
	if _, ok := findParagraph(from, paragraphID); !ok {
		return nil, nil, fmt.Errorf("version store: paragraph %s absent in %s", paragraphID, fromVersionID)
	}

	next := &Version{
		VersionID:   newID("ver"),
		DocumentID:  from.DocumentID,
		BaseID:      from.BaseID,
		ParentID:    from.VersionID,
		Owner:       owner,
		CreatedAt:   time.Now().UTC(),
		Note:        fmt.Sprintf("逐段回退 %s 至 %s 的状态", paragraphID, targetVersionID),
		Paragraphs:  cloneParagraphs(from.Paragraphs),
		ConflictIDs: append([]string(nil), from.ConflictIDs...),
		SourcePages: clonePages(from.SourcePages),
	}
	for index := range next.Paragraphs {
		if next.Paragraphs[index].ID == paragraphID {
			next.Paragraphs[index] = cloneOne(targetParagraph)
		}
	}

	if err := s.writeJSON(filepath.Join(versionsDir, next.VersionID+".json"), next); err != nil {
		return nil, nil, err
	}
	record := &Rollback{
		RollbackID:    newID("rb"),
		NewVersionID:  next.VersionID,
		FromVersionID: fromVersionID,
		DocumentID:    next.DocumentID,
		ParagraphID:   paragraphID,
		Owner:         owner,
		Reason:        reason,
		CreatedAt:     time.Now().UTC(),
	}
	if err := s.writeJSON(filepath.Join(rollbackDir, record.RollbackID+".json"), record); err != nil {
		return nil, nil, err
	}
	if err := s.writeJSON(latestFile, map[string]string{"version_id": next.VersionID}); err != nil {
		return nil, nil, err
	}
	return next, record, nil
}

// ListRollbacks returns rollback records oldest first.
func (s *Store) ListRollbacks() ([]Rollback, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, rollbackDir))
	if err != nil {
		return nil, fmt.Errorf("version store: list rollbacks: %w", err)
	}
	records := make([]Rollback, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.root, rollbackDir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var record Rollback
		if err := json.Unmarshal(data, &record); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].RollbackID < records[j].RollbackID })
	return records, nil
}

func findParagraph(snapshot *Version, paragraphID string) (merge.MergedParagraph, bool) {
	for _, paragraph := range snapshot.Paragraphs {
		if paragraph.ID == paragraphID {
			return paragraph, true
		}
	}
	return merge.MergedParagraph{}, false
}

func (s *Store) latestVersionID() string {
	data, err := os.ReadFile(filepath.Join(s.root, latestFile))
	if err != nil {
		return ""
	}
	var pointer struct {
		VersionID string `json:"version_id"`
	}
	if err := json.Unmarshal(data, &pointer); err != nil {
		return ""
	}
	return pointer.VersionID
}

// writeJSON writes to a temp file and renames it into place so readers
// never observe a partially written JSON file.
func (s *Store) writeJSON(relPath string, value any) error {
	target := filepath.Join(s.root, relPath)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("version store: mkdir: %w", err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("version store: encode: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".tmp-*")
	if err != nil {
		return fmt.Errorf("version store: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("version store: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("version store: close: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("version store: rename: %w", err)
	}
	return nil
}

func snapshotPages(pages map[string]source.Page) map[string]SourceSnapshot {
	out := make(map[string]SourceSnapshot, len(pages))
	for id, page := range pages {
		out[id] = SourceSnapshot(page)
	}
	return out
}

func clonePages(pages map[string]SourceSnapshot) map[string]SourceSnapshot {
	out := make(map[string]SourceSnapshot, len(pages))
	for id, page := range pages {
		out[id] = page
	}
	return out
}

func cloneParagraphs(paragraphs []merge.MergedParagraph) []merge.MergedParagraph {
	out := make([]merge.MergedParagraph, len(paragraphs))
	for index, paragraph := range paragraphs {
		out[index] = cloneOne(paragraph)
	}
	return out
}

func cloneOne(paragraph merge.MergedParagraph) merge.MergedParagraph {
	clone := paragraph
	if paragraph.Citations != nil {
		clone.Citations = append([]content.Citation(nil), paragraph.Citations...)
	}
	clone.Sources = append([]string(nil), paragraph.Sources...)
	return clone
}

func newID(prefix string) string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(raw[:])
}
