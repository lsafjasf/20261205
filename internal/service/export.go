package service

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"promptmatrix/internal/matrix"
	"promptmatrix/internal/store"
)

// ManifestCase is one reproducible expectation inside an exported package.
type ManifestCase struct {
	Key       string `json:"key"`
	Expected  string `json:"expected"`
	BasisHash string `json:"basisHash"`
	Confirmed bool   `json:"confirmed"`
}

// Manifest describes an exported, self-contained test package.
type Manifest struct {
	SpecVersion  int               `json:"specVersion"`
	ExportedAt   string            `json:"exportedAt"`
	MatrixHash   string            `json:"matrixHash"`
	HasOverrides bool              `json:"hasOverrides"`
	Cases        []ManifestCase    `json:"cases"`
	FileHashes   map[string]string `json:"fileHashes"`
}

const packageReadme = `Prompt Scenario Matrix - reproducible test package

Contents:
  matrix.json          matrix document (template, inputs, languages, models)
  mock_overrides.json  optional forced mock responses (may be absent)
  manifest.json        expectations, basis hashes and file checksums

Verification:
  matrix verify-package <this-file.zip>

All responses are produced by the built-in local mock provider, so the same
package always yields the same results without any network access.
`

// ExportPackage writes a deterministic zip bundle into the store directory.
// It returns the manifest and the absolute path of the created package.
func (s *Service) ExportPackage(actor string) (*Manifest, string, error) {
	s.Store.Lock()
	defer s.Store.Unlock()

	m, err := s.Store.LoadMatrix()
	if err != nil {
		return nil, "", err
	}
	matrixData, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, "", err
	}
	var overrideData []byte
	if data, readErr := os.ReadFile(s.Store.OverridesPath()); readErr == nil {
		overrideData = data
	} else if !os.IsNotExist(readErr) {
		return nil, "", readErr
	}

	manifest := &Manifest{
		SpecVersion:  1,
		ExportedAt:   s.stamp(),
		MatrixHash:   matrix.DocumentHash(m),
		HasOverrides: len(overrideData) > 0,
		Cases:        []ManifestCase{},
		FileHashes:   map[string]string{},
	}
	for _, r := range m.Results {
		manifest.Cases = append(manifest.Cases, ManifestCase{
			Key: r.Combo.Key(), Expected: r.Expected,
			BasisHash: r.BasisHash, Confirmed: r.Confirmed,
		})
	}
	manifest.FileHashes["matrix.json"] = hashHex(matrixData)
	if overrideData != nil {
		manifest.FileHashes["mock_overrides.json"] = hashHex(overrideData)
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, "", err
	}
	outPath := filepath.Join(s.Store.Dir,
		fmt.Sprintf("test-package-%s.zip", s.now().UTC().Format("20060102T150405Z")))

	files := []zipEntry{
		{Name: "README.txt", Data: []byte(packageReadme)},
		{Name: "matrix.json", Data: matrixData},
		{Name: "manifest.json", Data: manifestData},
	}
	if overrideData != nil {
		files = append(files, zipEntry{Name: "mock_overrides.json", Data: overrideData})
	}
	if err := writeDeterministicZip(outPath, files); err != nil {
		return nil, "", err
	}
	if err := s.Store.AppendEvent(store.Event{
		At:     s.now(),
		Action: store.ActionExport,
		Actor:  actor,
		ToHash: manifest.MatrixHash,
		Detail: fmt.Sprintf("exported %d cases to %s", len(manifest.Cases),
			filepath.Base(outPath)),
	}); err != nil {
		return nil, "", err
	}
	return manifest, outPath, nil
}

type zipEntry struct {
	Name string
	Data []byte
}

func writeDeterministicZip(path string, entries []zipEntry) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, e := range entries {
		header := &zip.FileHeader{
			Name:     e.Name,
			Method:   zip.Deflate,
			Modified: time.Time{},
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		if _, err := w.Write(e.Data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func hashHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
