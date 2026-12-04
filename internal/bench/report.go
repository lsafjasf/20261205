package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ArchiveReport writes the run report as indented JSON into dir, both as a
// timestamped evidence file and as latest.json for the eval page.
func ArchiveReport(rep Report, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create results dir: %w", err)
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal report: %w", err)
	}
	stamped := filepath.Join(dir, "evidence-"+rep.RunID+".json")
	if err := os.WriteFile(stamped, data, 0o644); err != nil {
		return "", fmt.Errorf("write evidence: %w", err)
	}
	latest := filepath.Join(dir, "latest.json")
	if err := os.WriteFile(latest, data, 0o644); err != nil {
		return "", fmt.Errorf("write latest: %w", err)
	}
	return stamped, nil
}

// LoadReport reads a previously archived report (e.g. latest.json).
func LoadReport(path string) (Report, error) {
	var rep Report
	data, err := os.ReadFile(path)
	if err != nil {
		return rep, fmt.Errorf("read report: %w", err)
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return rep, fmt.Errorf("parse report: %w", err)
	}
	return rep, nil
}
