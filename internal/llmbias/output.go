package llmbias

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
)

func WriteArtifacts(report Report, outputs OutputPaths) error {
	if err := writeJSONFile(outputs.OrderSamples, report.OrderSamples); err != nil {
		return fmt.Errorf("write order samples: %w", err)
	}
	if err := writeJSONFile(outputs.BiasRecords, report.Biases); err != nil {
		return fmt.Errorf("write bias records: %w", err)
	}
	if err := writeJSONFile(outputs.Result, report); err != nil {
		return fmt.Errorf("write calibration result: %w", err)
	}
	if err := writeJSONFile(outputs.Report, report); err != nil {
		return fmt.Errorf("write calibration report: %w", err)
	}
	if err := writeHTMLFile(outputs.Page, report); err != nil {
		return fmt.Errorf("write calibration page: %w", err)
	}
	return nil
}

func writeJSONFile(path string, value any) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return err
	}
	return writeFileAtomic(path, buffer.Bytes())
}

func writeHTMLFile(path string, report Report) error {
	funcs := template.FuncMap{
		"pct": func(value float64) string {
			return fmt.Sprintf("%.2f%%", value*100)
		},
		"fixed": func(value float64, precision int) string {
			return fmt.Sprintf("%.*f", precision, value)
		},
		"statusClass": func(ok bool) string {
			if ok {
				return "pass"
			}
			return "fail"
		},
	}
	page, err := template.New("calibration").Funcs(funcs).Parse(calibrationPageTemplate)
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := page.Execute(&buffer, report); err != nil {
		return err
	}
	return writeFileAtomic(path, buffer.Bytes())
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
