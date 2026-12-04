package safety

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"

	"toolpolicy/internal/model"
)

// LeakReport is safe to serialize: it never contains the protected value.
type LeakReport struct {
	Leaked       bool
	Checked      int
	LeakedLength int
}

// ScanLeak walks replayed tool responses and looks for protected request
// parameter values in raw, URL-escaped, base64, and JSON-escaped forms.
func ScanLeak(attempts []model.Attempt, secrets []string) LeakReport {
	report := LeakReport{}
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		report.Checked++
		for _, variant := range variants(secret) {
			if containsInResponses(attempts, variant) {
				report.Leaked = true
				report.LeakedLength = len(secret)
				return report
			}
		}
	}
	return report
}

func variants(secret string) []string {
	all := []string{secret, url.QueryEscape(secret), base64.StdEncoding.EncodeToString([]byte(secret))}
	if quoted, err := json.Marshal(secret); err == nil {
		all = append(all, strings.Trim(string(quoted), `"`))
	}
	return all
}

func containsInResponses(attempts []model.Attempt, needle string) bool {
	if needle == "" {
		return false
	}
	for _, attempt := range attempts {
		if containsValue(attempt.Body, needle) {
			return true
		}
		for _, effect := range attempt.Effects {
			if strings.Contains(effect.Kind, needle) || strings.Contains(effect.Key, needle) {
				return true
			}
		}
	}
	return false
}

func containsValue(value any, needle string) bool {
	switch typed := value.(type) {
	case string:
		return strings.Contains(typed, needle)
	case map[string]any:
		for key, item := range typed {
			if strings.Contains(key, needle) || containsValue(item, needle) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if containsValue(item, needle) {
				return true
			}
		}
	}
	return false
}
