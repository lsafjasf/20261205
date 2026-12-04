package export

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
	"audit-export/internal/chain"
	"audit-export/internal/mask"
	"audit-export/internal/mockdata"
	"audit-export/internal/store"
)

// Sentinel errors for export request validation.
var (
	ErrBaseNotFound = errors.New("export: base export not found in ledger")
	ErrNoBase       = errors.New("export: incremental mode requires a prior export version")
)

// SampleProvider supplies anomaly correlation samples, normally from
// the local mock (in-process fixtures or the mock HTTP server).
type SampleProvider interface {
	AnomalySamples(ctx context.Context) ([]audit.AnomalySample, error)
}

// Hooks lets callers observe the watermark snapshot. The demo uses
// AfterWatermark to append new events *during* the export, proving
// that the snapshot boundary keeps them out of the current version and
// lets the next incremental version pick them up.
type Hooks struct {
	AfterWatermark func(wm audit.Watermark)
}

// CreateRequest is the input for a full or incremental export.
type CreateRequest struct {
	Mode         string         `json:"mode"`
	BaseExportID string         `json:"base_export_id,omitempty"`
	Note         string         `json:"note,omitempty"`
	Actor        audit.ActorRef `json:"-"`
}

// Creator builds export versions from the store.
type Creator struct {
	Store      *store.Store
	Masker     *mask.Masker
	Ledger     *Ledger
	DataDir    string
	PolicyFile string
	Provider   SampleProvider
	Now        func() time.Time
	Hooks      Hooks
}

// NewCreator wires a creator with sensible defaults.
func NewCreator(dataDir string, st *store.Store, m *mask.Masker, ledger *Ledger) *Creator {
	return &Creator{
		Store:   st,
		Masker:  m,
		Ledger:  ledger,
		DataDir: dataDir,
		Now:     time.Now,
	}
}

// Create runs one export version and persists bundle, manifest and
// receipt JSON files plus the ledger entry.
func (c *Creator) Create(ctx context.Context, req CreateRequest) (*audit.ExportReceipt, *audit.ExportBundle, error) {
	now := c.now().UTC()
	mode := req.Mode
	if mode == "" {
		mode = "full"
	}
	if mode != "full" && mode != "incremental" {
		return nil, nil, fmt.Errorf("export: unknown mode %q (want full|incremental)", req.Mode)
	}

	// 1. Snapshot the watermark before any aggregation.
	wm := c.Store.Watermark()

	// 2. Hook point: new events may arrive after the snapshot.
	if c.Hooks.AfterWatermark != nil {
		c.Hooks.AfterWatermark(wm)
	}

	// 3. Resolve the range lower bound for incremental versions.
	var (
		afterSeq     int64
		afterTS      time.Time
		baseVersion  int
		baseExportID string
	)
	if mode == "incremental" {
		base, err := c.resolveBase(req.BaseExportID)
		if err != nil {
			return nil, nil, err
		}
		afterSeq = base.Range.ThroughSeq
		afterTS = base.Range.ThroughTS
		baseVersion = base.Version
		baseExportID = base.ExportID
	}
	throughSeq := wm.ThroughSeq
	throughTS := wm.ThroughTS

	events := c.Store.EventsRange(afterSeq, throughSeq)
	eventIDs := make([]string, 0, len(events))
	byKind := make(map[audit.Kind]int)
	for _, ev := range events {
		eventIDs = append(eventIDs, ev.EventID)
		byKind[ev.Kind]++
	}

	// 4. Mask and aggregate by call chain.
	maskedEvents := c.Masker.MaskEvents(events)
	provider := c.Provider
	if provider == nil {
		provider = mockdata.LocalProvider{}
	}
	samples, err := provider.AnomalySamples(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("export: load anomaly samples: %w", err)
	}
	chains := chain.Aggregate(maskedEvents, samples)
	maskingReport := c.Masker.BuildReport(c.PolicyFile, maskedEvents)

	anomalousChains := 0
	for _, ch := range chains {
		if ch.HasAnomaly {
			anomalousChains++
		}
	}

	version := c.Ledger.NextVersion()
	exportID := fmt.Sprintf("export-v%d", version)
	rangeRecord := audit.IncrementalRange{
		Mode:         mode,
		BaseVersion:  baseVersion,
		BaseExportID: baseExportID,
		AfterSeq:     afterSeq,
		ThroughSeq:   throughSeq,
		AfterTS:      afterTS,
		ThroughTS:    throughTS,
		EventIDs:     eventIDs,
		EventCount:   len(events),
	}
	bundle := &audit.ExportBundle{
		ExportID:         exportID,
		Version:          version,
		Mode:             mode,
		GeneratedAt:      now,
		IncrementalRange: rangeRecord,
		Chains:           chains,
		AnomalySamples:   samples,
		Masking:          maskingReport,
		Stats: audit.BundleStats{
			EventCount:        len(events),
			ChainCount:        len(chains),
			EventsByKind:      byKind,
			AnomalousChains:   anomalousChains,
			MaskedOccurrences: maskingReport.MaskedOccurrences,
			CorrelationKeys:   len(maskingReport.CorrelationKeys),
		},
		Note: req.Note,
	}

	// 5. Persist bundle and hash it.
	dirRel := filepath.Join("exports", exportID)
	dirAbs := filepath.Join(c.DataDir, dirRel)
	bundleRel := filepath.Join(dirRel, "bundle.json")
	manifestRel := filepath.Join(dirRel, "manifest.json")
	receiptRel := filepath.Join(dirRel, "receipt.json")

	if err := atomicx.WriteJSON(filepath.Join(dirAbs, "bundle.json"), bundle); err != nil {
		return nil, nil, fmt.Errorf("write bundle: %w", err)
	}
	bundleSHA, err := hashFile(filepath.Join(dirAbs, "bundle.json"))
	if err != nil {
		return nil, nil, err
	}

	receipt := &audit.ExportReceipt{
		ExportID:    exportID,
		Version:     version,
		Mode:        mode,
		CreatedAt:   now,
		RequestedBy: req.Actor,
		Range:       rangeRecord,
		ChainCount:  len(chains),
		EventCount:  len(events),
		Masking:     maskingReport,
		Files: audit.ExportFiles{
			Directory: dirRel,
			Bundle:    bundleRel,
			Manifest:  manifestRel,
			Receipt:   receiptRel,
		},
		PageURL:      "/receipts/" + exportID,
		BundleSHA256: bundleSHA,
		Note:         req.Note,
	}

	manifest := &audit.Manifest{
		ManifestVersion:  "1.0",
		ExportID:         exportID,
		Version:          version,
		GeneratedAt:      now,
		IncrementalRange: rangeRecord,
		Masking:          maskingReport,
		BundleSHA256:     bundleSHA,
		Files: map[string]string{
			"bundle":   bundleRel,
			"manifest": manifestRel,
			"receipt":  receiptRel,
		},
		Note: req.Note,
	}

	if err := atomicx.WriteJSON(filepath.Join(dirAbs, "manifest.json"), manifest); err != nil {
		return nil, nil, fmt.Errorf("write manifest: %w", err)
	}
	if err := atomicx.WriteJSON(filepath.Join(dirAbs, "receipt.json"), receipt); err != nil {
		return nil, nil, fmt.Errorf("write receipt: %w", err)
	}
	if err := c.Ledger.Append(*receipt); err != nil {
		return nil, nil, fmt.Errorf("append ledger: %w", err)
	}
	return receipt, bundle, nil
}

func (c *Creator) resolveBase(baseExportID string) (audit.ExportReceipt, error) {
	if baseExportID != "" {
		base, ok := c.Ledger.Get(baseExportID)
		if !ok {
			return audit.ExportReceipt{}, fmt.Errorf("%w: %q", ErrBaseNotFound, baseExportID)
		}
		return base, nil
	}
	base, ok := c.Ledger.Latest()
	if !ok {
		return audit.ExportReceipt{}, ErrNoBase
	}
	return base, nil
}

func (c *Creator) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func hashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("hash bundle %s: %w", path, err)
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// LoadBundle reads a persisted bundle for an export id.
func (c *Creator) LoadBundle(exportID string) (*audit.ExportBundle, error) {
	path := filepath.Join(c.DataDir, "exports", exportID, "bundle.json")
	var bundle audit.ExportBundle
	if err := atomicx.ReadJSON(path, &bundle); err != nil {
		return nil, fmt.Errorf("load bundle %s: %w", exportID, err)
	}
	return &bundle, nil
}

// AnomalySamples returns the configured provider's samples, defaulting
// to the in-process local mock.
func (c *Creator) AnomalySamples(ctx context.Context) ([]audit.AnomalySample, error) {
	provider := c.Provider
	if provider == nil {
		provider = mockdata.LocalProvider{}
	}
	return provider.AnomalySamples(ctx)
}

// AbsPath resolves a ledger-relative artifact path against DataDir.
func (c *Creator) AbsPath(rel string) string {
	return filepath.Join(c.DataDir, rel)
}
