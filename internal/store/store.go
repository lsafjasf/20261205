// Package store persists all runtime JSON documents under a data directory
// using temp-file + atomic rename. Manual price/traffic changes are kept as
// append-only version logs; forecast results are snapshotted and never
// overwritten in place for a published cycle.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"usageforecast/internal/domain"
)

// ErrNotFound wraps os.ErrNotExist for typed callers.
var ErrNotFound = errors.New("store: document not found")

// Runtime file names.
const (
	HistoryFile         = "history.json"
	ResultFile          = "result.json"
	DeviationsFile      = "deviations.json"
	CorrectionsFile     = "corrections.json"
	PriceVersionsFile   = "price_versions.json"
	TrafficVersionsFile = "traffic_versions.json"
	ResultsDir          = "results"
	SnapshotsDir        = "snapshots"
	ActualsDir          = "actuals"
	PageFile            = "page.html"
)

// Config file names (manual inputs shipped in the repo).
const (
	PricesConfigFile  = "prices.json"
	BudgetsConfigFile = "budgets.json"
)

// WriteJSON marshals indented JSON and atomically renames a temp file.
func WriteJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ReadJSON unmarshals a JSON file; missing files return ErrNotFound.
func ReadJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return err
	}
	if err := json.Unmarshal(data, value); err != nil {
		return err
	}
	return nil
}

func path(dir, name string) string { return filepath.Join(dir, name) }

// LoadPricesConfig reads the manual price adjustment JSON file.
func LoadPricesConfig(configDir string) (domain.PriceBook, error) {
	var book domain.PriceBook
	err := ReadJSON(filepath.Join(configDir, PricesConfigFile), &book)
	return book, err
}

// LoadBudgetsConfig reads the manual budget-range JSON file.
func LoadBudgetsConfig(configDir string) (domain.BudgetDoc, error) {
	var doc domain.BudgetDoc
	err := ReadJSON(filepath.Join(configDir, BudgetsConfigFile), &doc)
	return doc, err
}

func SaveHistory(dir string, h domain.History) error {
	return WriteJSON(path(dir, HistoryFile), h)
}

func LoadHistory(dir string) (domain.History, error) {
	var h domain.History
	err := ReadJSON(path(dir, HistoryFile), &h)
	return h, err
}

func SaveResult(dir string, r *domain.Result) error {
	return WriteJSON(path(dir, ResultFile), r)
}

func LoadResult(dir string) (*domain.Result, error) {
	var r domain.Result
	if err := ReadJSON(path(dir, ResultFile), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// SaveForecastArtifact writes a named published forecast (e.g.
// results/2026-11.forecast.json) and returns its path.
func SaveForecastArtifact(dir, relativeName string, r *domain.Result) (string, error) {
	full := filepath.Join(dir, relativeName)
	if err := WriteJSON(full, r); err != nil {
		return "", err
	}
	return full, nil
}

// LoadForecastArtifact reads a named forecast artifact.
func LoadForecastArtifact(dir, relativeName string) (*domain.Result, error) {
	var r domain.Result
	if err := ReadJSON(filepath.Join(dir, relativeName), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// SaveSnapshot copies the result into snapshots/<runID>.json.
func SaveSnapshot(dir string, r *domain.Result) (string, error) {
	name := filepath.Join(SnapshotsDir, r.RunID+".json")
	return SaveForecastArtifact(dir, name, r)
}

func SaveDeviationLog(dir string, log domain.DeviationLog) error {
	return WriteJSON(path(dir, DeviationsFile), log)
}

func LoadDeviationLog(dir string) (domain.DeviationLog, error) {
	var log domain.DeviationLog
	err := ReadJSON(path(dir, DeviationsFile), &log)
	if errors.Is(err, ErrNotFound) {
		return domain.DeviationLog{}, nil
	}
	return log, err
}

func SaveCorrections(dir string, cs []domain.Correction) error {
	return WriteJSON(path(dir, CorrectionsFile), domain.CorrectionStore{Corrections: cs})
}

func LoadCorrections(dir string) ([]domain.Correction, error) {
	var store domain.CorrectionStore
	err := ReadJSON(path(dir, CorrectionsFile), &store)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return store.Corrections, err
}

func LoadPriceVersions(dir string) (domain.PriceVersionLog, error) {
	var log domain.PriceVersionLog
	err := ReadJSON(path(dir, PriceVersionsFile), &log)
	if errors.Is(err, ErrNotFound) {
		return domain.PriceVersionLog{}, nil
	}
	return log, err
}

// AppendPriceVersion appends one retained price version and persists the log.
func AppendPriceVersion(dir string, rec domain.PriceVersionRecord) (domain.PriceVersionLog, error) {
	log, err := LoadPriceVersions(dir)
	if err != nil {
		return log, err
	}
	for _, v := range log.Versions {
		if v.Version == rec.Version {
			return log, &VersionExistsError{Kind: "price", ID: rec.Version}
		}
	}
	log.Versions = append(log.Versions, rec)
	if err := WriteJSON(path(dir, PriceVersionsFile), log); err != nil {
		return log, err
	}
	return log, nil
}

// CurrentPriceBook returns the newest retained price version when the log has
// entries, otherwise the shipped config baseline.
func CurrentPriceBook(configDir, dataDir string) (domain.PriceBook, domain.PriceVersionLog, error) {
	log, err := LoadPriceVersions(dataDir)
	if err != nil {
		return domain.PriceBook{}, log, err
	}
	if len(log.Versions) > 0 {
		return log.Versions[len(log.Versions)-1].Book, log, nil
	}
	book, err := LoadPricesConfig(configDir)
	return book, log, err
}

func LoadTrafficLog(dir string) (domain.TrafficVersionLog, error) {
	var log domain.TrafficVersionLog
	err := ReadJSON(path(dir, TrafficVersionsFile), &log)
	if errors.Is(err, ErrNotFound) {
		return domain.TrafficVersionLog{}, nil
	}
	return log, err
}

// AppendTrafficAdjustment appends one retained traffic adjustment version.
func AppendTrafficAdjustment(dir string, adj domain.TrafficAdjustment) (domain.TrafficVersionLog, error) {
	log, err := LoadTrafficLog(dir)
	if err != nil {
		return log, err
	}
	for _, a := range log.Adjustments {
		if a.VersionID == adj.VersionID {
			return log, &VersionExistsError{Kind: "traffic", ID: adj.VersionID}
		}
	}
	log.Adjustments = append(log.Adjustments, adj)
	if err := WriteJSON(path(dir, TrafficVersionsFile), log); err != nil {
		return log, err
	}
	return log, nil
}

// VersionExistsError indicates a duplicate version id.
type VersionExistsError struct {
	Kind string
	ID   string
}

func (e *VersionExistsError) Error() string {
	return "store: " + e.Kind + " version already exists: " + e.ID
}

// WritePage writes the rendered HTML page next to the result.
func WritePage(dir string, html []byte) error {
	return os.WriteFile(path(dir, PageFile), html, 0o644)
}
