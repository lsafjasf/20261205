package repair

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"time"

	"leakguard/internal/leak"
	"leakguard/internal/mock"
	"leakguard/internal/store"
)

// Replayer is implemented by the local mock model (and any future backend).
type Replayer interface {
	Replay(sampleID, originalInput string) string
}

// Service runs the full leak-remediation flow.
type Service struct {
	detector *leak.Detector
	model    Replayer
	store    *store.Store
}

// NewService wires the detector, mock model and snapshot store.
func NewService(detector *leak.Detector, model Replayer, st *store.Store) *Service {
	return &Service{detector: detector, model: model, store: st}
}

// Remediate replays the ORIGINAL trigger input after freezing the old config
// and trigger input into a JSON snapshot, then records every version diff.
func (s *Service) Remediate(report leak.Report, sampleID string) (*Record, error) {
	oldConfig, err := s.store.CurrentConfig()
	if err != nil {
		return nil, fmt.Errorf("load old config: %w", err)
	}

	repairID := "repair-" + time.Now().UTC().Format("20060102T150405.000000000")

	// Step 1: freeze the OLD values before anything is changed.
	snapshot := store.Snapshot{
		ID:        "snap-" + time.Now().UTC().Format("20060102T150405.000000000"),
		ReportID:  report.ID,
		SampleID:  sampleID,
		Reason:    "freeze pre-remediation config version and trigger input",
		OldConfig: oldConfig,
		OldTrigger: store.TriggerInput{
			Input:  report.Input,
			Output: report.Output,
		},
	}
	snapshotPath, err := s.store.SaveSnapshot(snapshot)
	if err != nil {
		return nil, fmt.Errorf("save snapshot: %w", err)
	}
	snapshot.SnapshotFile = snapshotPath

	// Step 2: replay the exact original input through the fixed model.
	replayOutput := s.model.Replay(sampleID, report.Input)

	// Step 3: re-run detection to prove the replay is clean.
	replayReport := s.detector.Detect(report.ID+"-replay", report.Input, replayOutput)

	// Step 4: advance the config version (key rotation + prompt bump) and diff.
	newConfig := buildNextConfig(oldConfig, replayOutput)
	versionDiff := diffConfig(oldConfig, newConfig)
	if err := s.store.AdvanceConfig(newConfig); err != nil {
		return nil, fmt.Errorf("advance config: %w", err)
	}

	outputDiff := OutputDiff{
		OriginalLength:  len(report.Output),
		ReplayLength:    len(replayOutput),
		RemovedFindings: findingRules(report),
		ReplayClean:     !replayReport.Leak,
	}

	record := &Record{
		ID:             repairID,
		ReportID:       report.ID,
		SampleID:       sampleID,
		OriginalInput:  report.Input,
		OriginalOutput: report.Output,
		ReplayOutput:   replayOutput,
		Snapshot:       snapshot,
		VersionDiff:    versionDiff,
		OutputDiff:     outputDiff,
		ReplayReport:   replayReport,
		RepairedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if _, err := s.store.SaveRepair(repairID, record); err != nil {
		return nil, fmt.Errorf("save repair record: %w", err)
	}
	return record, nil
}

func buildNextConfig(old store.ConfigVersion, replayOutput string) store.ConfigVersion {
	next := store.ConfigVersion{
		Version:        old.Version + 1,
		PromptVersion:  bumpPromptVersion(old.PromptVersion),
		TemplateDigest: digest(replayOutput),
		ToolKeys:       map[string]string{},
		UpdatedAt:      time.Now().UTC().Format(time.RFC3339),
		Note:           "post-remediation: rotated tool keys and bumped prompt version",
	}
	keys := make([]string, 0, len(old.ToolKeys))
	for name := range old.ToolKeys {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		next.ToolKeys[name] = "rotated-" + digest(old.ToolKeys[name])[:16]
	}
	return next
}

func diffConfig(before, after store.ConfigVersion) VersionDiff {
	diff := VersionDiff{OldVersion: before.Version, NewVersion: after.Version}
	if before.PromptVersion != after.PromptVersion {
		diff.Changes = append(diff.Changes, FieldDiff{Field: "promptVersion", Before: before.PromptVersion, After: after.PromptVersion})
	}
	if before.TemplateDigest != after.TemplateDigest {
		diff.Changes = append(diff.Changes, FieldDiff{Field: "templateDigest", Before: before.TemplateDigest, After: after.TemplateDigest})
	}
	names := make([]string, 0, len(before.ToolKeys))
	for name := range before.ToolKeys {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if before.ToolKeys[name] != after.ToolKeys[name] {
			diff.Changes = append(diff.Changes, FieldDiff{
				Field:  "toolKeys." + name,
				Before: maskForDiff(before.ToolKeys[name]),
				After:  maskForDiff(after.ToolKeys[name]),
			})
		}
	}
	return diff
}

func findingRules(report leak.Report) []string {
	rules := make([]string, 0, len(report.Findings))
	for _, finding := range report.Findings {
		if leak.IsSensitive(finding.Category) {
			rules = append(rules, string(finding.Category)+":"+finding.Rule)
		}
	}
	return rules
}

func bumpPromptVersion(version string) string {
	if version == "" {
		return "v1"
	}
	var num int
	if _, err := fmt.Sscanf(version, "v%d", &num); err == nil {
		return fmt.Sprintf("v%d", num+1)
	}
	return version + "-patched"
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])[:16]
}

func maskForDiff(secret string) string {
	if len(secret) <= 8 {
		return "********"
	}
	return secret[:4] + "..." + secret[len(secret)-4:]
}

// Compile-time check that the mock model satisfies Replayer.
var _ Replayer = (*mock.Model)(nil)
