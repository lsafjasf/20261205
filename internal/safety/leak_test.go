package safety

import (
	"encoding/base64"
	"net/url"
	"testing"

	"toolpolicy/internal/model"
)

func TestScanLeakVariants(t *testing.T) {
	secret := "sk-live-demo-key-0000001"
	attempts := []model.Attempt{
		{Body: map[string]any{"profile": map[string]any{"keys": []any{secret}}}},
	}
	report := ScanLeak(attempts, []string{secret})
	if !report.Leaked || report.Checked != 1 || report.LeakedLength != len(secret) {
		t.Fatalf("raw scan report=%+v", report)
	}

	for name, encoded := range map[string]string{
		"url":    url.QueryEscape(secret),
		"base64": base64.StdEncoding.EncodeToString([]byte(secret)),
	} {
		t.Run(name, func(t *testing.T) {
			report := ScanLeak([]model.Attempt{{Body: map[string]any{"echo": encoded}}}, []string{secret})
			if !report.Leaked {
				t.Fatalf("%s encoded value was not detected", name)
			}
		})
	}
}

func TestScanLeakRedacted(t *testing.T) {
	secret := "sk-live-demo-key-0000001"
	attempts := []model.Attempt{{Body: map[string]any{"api_key": "[REDACTED]"}}}
	report := ScanLeak(attempts, []string{secret})
	if report.Leaked || report.Checked != 1 {
		t.Fatalf("redacted report=%+v", report)
	}
}

func TestScanLeakChecksShortProtectedValues(t *testing.T) {
	report := ScanLeak([]model.Attempt{{Body: map[string]any{"value": "abc"}}}, []string{"abc"})
	if !report.Leaked || report.Checked != 1 {
		t.Fatalf("short report=%+v", report)
	}
}

func TestScanLeakIgnoresEmptyValues(t *testing.T) {
	report := ScanLeak([]model.Attempt{{Body: map[string]any{"value": ""}}}, []string{""})
	if report.Leaked || report.Checked != 0 {
		t.Fatalf("empty report=%+v", report)
	}
}
