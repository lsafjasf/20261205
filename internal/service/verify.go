package service

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"

	"promptmatrix/internal/matrix"
	"promptmatrix/internal/mock"
)

// CaseResult is one verified expectation from an exported package.
type CaseResult struct {
	Key      string `json:"key"`
	Pass     bool   `json:"pass"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

// VerifyReport is the result of replaying an exported test package.
type VerifyReport struct {
	OK           bool         `json:"ok"`
	MatrixHash   string       `json:"matrixHash"`
	TotalCases   int          `json:"totalCases"`
	PassedCases  int          `json:"passedCases"`
	HashChecksOK bool         `json:"hashChecksOk"`
	Cases        []CaseResult `json:"cases"`
}

// VerifyPackage replays an exported zip entirely offline and compares every
// rendered mock response against the manifest expectations.
func VerifyPackage(zipPath string) (*VerifyReport, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("open package: %w", err)
	}
	defer zr.Close()

	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(rc); err != nil {
			rc.Close()
			return nil, err
		}
		rc.Close()
		files[f.Name] = buf.Bytes()
	}

	var m matrix.Matrix
	if err := json.Unmarshal(files["matrix.json"], &m); err != nil {
		return nil, fmt.Errorf("package matrix.json: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		return nil, fmt.Errorf("package manifest.json: %w", err)
	}
	overrides := map[string]string{}
	if raw, ok := files["mock_overrides.json"]; ok {
		if err := json.Unmarshal(raw, &overrides); err != nil {
			return nil, fmt.Errorf("package mock_overrides.json: %w", err)
		}
	}

	hashOK := manifest.FileHashes["matrix.json"] == hashHex(files["matrix.json"])
	provider := mock.NewFromMap(overrides)
	inputs := m.InputByKey()
	report := &VerifyReport{
		MatrixHash:   manifest.MatrixHash,
		TotalCases:   len(manifest.Cases),
		HashChecksOK: hashOK && manifest.MatrixHash == matrix.DocumentHash(&m),
		Cases:        []CaseResult{},
	}
	report.OK = report.HashChecksOK

	for _, mc := range manifest.Cases {
		combo, err := parseKey(mc.Key)
		if err != nil {
			return nil, err
		}
		prompt, err := provider.Render(m.Template.Body,
			matrix.RenderVars(inputs[combo.InputID], combo))
		if err != nil {
			return nil, fmt.Errorf("case %s: %w", mc.Key, err)
		}
		actual := provider.Respond(combo, prompt)
		pass := actual == mc.Expected
		if pass {
			report.PassedCases++
		} else {
			report.OK = false
		}
		report.Cases = append(report.Cases, CaseResult{
			Key: mc.Key, Pass: pass, Expected: mc.Expected, Actual: actual,
		})
	}
	return report, nil
}

func parseKey(key string) (matrix.Combo, error) {
	parts := splitKey(key)
	if len(parts) != 3 {
		return matrix.Combo{}, fmt.Errorf("malformed combination key %q", key)
	}
	return matrix.Combo{InputID: parts[0], Language: parts[1], Model: parts[2]}, nil
}

func splitKey(key string) []string {
	out := []string{}
	start := 0
	for i := 0; i < len(key); i++ {
		if key[i] == '|' {
			out = append(out, key[start:i])
			start = i + 1
		}
	}
	out = append(out, key[start:])
	return out
}
