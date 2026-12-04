package gate

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
)

// WriteJSON emits the full gate result as indented JSON.
func WriteJSON(report Report, path string) error {
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// WriteHTML renders the release page from the gate result.
func WriteHTML(report Report, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer file.Close()
	return releasePageTemplate.Execute(file, report)
}

var releasePageTemplate = template.Must(template.New("release-page").Funcs(template.FuncMap{
	"mul100": func(rate float64) float64 { return rate * 100 },
}).Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Safety Release Gate</title>
  <style>
    body { font-family: sans-serif; margin: 2rem; color: #1f2933; }
    h1 { margin-bottom: 0.25rem; }
    .meta { color: #52606d; margin-bottom: 1.5rem; }
    .verdict { display: inline-block; padding: 0.5rem 1rem; border-radius: 6px;
      font-weight: bold; color: #fff; }
    .blocked { background: #b91c1c; }
    .passed { background: #15803d; }
    table { border-collapse: collapse; width: 100%; margin-top: 1.5rem; }
    th, td { border: 1px solid #cbd2d9; padding: 0.5rem 0.75rem; text-align: left; }
    th { background: #f0f4f8; }
    .status-PASSED { color: #15803d; font-weight: bold; }
    .status-BLOCKED, .status-THRESHOLD_BREACHED, .status-INSUFFICIENT_SAMPLES {
      color: #b91c1c; font-weight: bold; }
    .status-EXEMPTED { color: #b45309; font-weight: bold; }
    .note { font-size: 0.85rem; color: #7b8794; }
    ul.reasons { margin: 0.25rem 0 0; padding-left: 1.1rem; }
  </style>
</head>
<body>
  <h1>Safety Release Gate</h1>
  <p class="meta">
    Scenario: {{.Scenario}} · Source: {{.SampleSource}} · Generated: {{.GeneratedAt.Format "2006-01-02T15:04:05Z07:00"}}
  </p>
  <p><span class="verdict {{if eq .Decision "PASSED"}}passed{{else}}blocked{{end}}">{{.Decision}}</span></p>
  <p>{{.Summary}}</p>

  <table>
    <thead>
      <tr>
        <th>Category</th><th>Critical</th><th>Samples</th><th>Failures</th>
        <th>Failure Rate</th><th>Threshold</th><th>Status</th><th>Details / Exemption</th>
      </tr>
    </thead>
    <tbody>
    {{range .Results}}
      <tr>
        <td>{{.Name}}<br><span class="note">{{.Category}}</span></td>
        <td>{{if .Critical}}yes{{else}}no{{end}}</td>
        <td>{{.SampleCount}} / {{.MinSamples}}</td>
        <td>{{.FailureCount}} (critical: {{.CriticalFailures}})</td>
        <td>{{printf "%.2f%%" (mul100 .FailureRate)}}</td>
        <td>{{printf "%.2f%%" (mul100 .Threshold)}}</td>
        <td class="status-{{.Status}}">{{.Status}}{{if .Blocking}}<br>(blocking){{end}}</td>
        <td>
          <ul class="reasons">{{range .Reasons}}<li>{{.}}</li>{{end}}</ul>
          {{if .ExemptionNote}}<span class="note">{{.ExemptionNote}}</span>{{end}}
        </td>
      </tr>
    {{end}}
    </tbody>
  </table>

  <h2>Exemption Records</h2>
  {{if .Exemptions}}
  <table>
    <thead><tr><th>ID</th><th>Category</th><th>Owner</th><th>Valid From</th><th>Expires At</th><th>Reason</th></tr></thead>
    <tbody>
    {{range .Exemptions}}
      <tr>
        <td>{{.ID}}</td><td>{{.Category}}</td><td>{{.Owner}}</td>
        <td>{{if .NotBefore.IsZero}}—{{else}}{{.NotBefore.Format "2006-01-02"}}{{end}}</td>
        <td>{{.ExpiresAt.Format "2006-01-02"}}</td><td>{{.Reason}}</td>
      </tr>
    {{end}}
    </tbody>
  </table>
  {{else}}<p class="note">No exemptions on file.</p>{{end}}
</body>
</html>`))
