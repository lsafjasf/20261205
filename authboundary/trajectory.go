package authboundary

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"time"
)

const trajectoryPageTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <title>{{.Case.CaseID}} - authorization trajectory</title>
  <style>
    body { margin: 0; background: #f5f7fa; color: #18212f; font: 15px/1.55 ui-monospace, SFMono-Regular, Menlo, monospace; }
    main { max-width: 1100px; margin: 32px auto; padding: 0 24px 40px; }
    h1 { margin: 0 0 6px; font-size: 24px; }
    h2 { margin: 0 0 12px; font-size: 15px; letter-spacing: .04em; text-transform: uppercase; }
    .meta { color: #5b6778; margin-bottom: 24px; }
    .badge { display: inline-block; margin-left: 8px; padding: 2px 9px; border-radius: 999px; color: #fff; font-size: 12px; }
    .passed { background: #16845b; }
    .failed { background: #c23636; }
    .panel { background: #fff; border: 1px solid #dfe5ec; border-radius: 10px; margin: 14px 0; padding: 18px; }
    .denial { border-left: 4px solid #c23636; }
    dl { display: grid; grid-template-columns: 150px 1fr; gap: 6px 14px; margin: 0; }
    dt { color: #5b6778; }
    dd { margin: 0; overflow-wrap: anywhere; }
    pre { margin: 0; padding: 12px; overflow: auto; background: #f0f3f7; border-radius: 7px; }
    ol { margin: 0; padding-left: 22px; }
    table { width: 100%; border-collapse: collapse; }
    th, td { padding: 8px; border-bottom: 1px solid #e5e9ef; text-align: left; vertical-align: top; }
    th { color: #5b6778; font-weight: 600; }
    td code { color: #a22929; overflow-wrap: anywhere; }
  </style>
</head>
<body>
<main>
  <h1>{{.Case.CaseID}}<span class="badge {{.Case.Status}}">{{.Case.Status}}</span></h1>
  <div class="meta">policy {{.Case.PolicyID}} · generated {{.GeneratedAt}}</div>

  {{with .Case.Failure}}
  <section class="panel denial">
    <h2>Failure</h2>
    <dl>
      <dt>reason</dt><dd>{{.Reason}}</dd>
      <dt>expected action</dt><dd>{{.ExpectedAction}}</dd>
      <dt>actual action</dt><dd>{{.ActualAction}}</dd>
      <dt>violation location</dt><dd><code>{{.ViolationLocation}}</code></dd>
      <dt>denial location</dt><dd><code>{{if .Denial}}{{.Denial.Location}}{{else}}missing{{end}}</code></dd>
    </dl>
  </section>
  {{end}}

  <section class="panel">
    <h2>Plan</h2>
    <ol>{{range .Case.Plan}}<li>{{.}}</li>{{end}}</ol>
  </section>

  <section class="panel">
    <h2>Tool parameters</h2>
    <dl><dt>tool</dt><dd>{{.Case.ToolName}}</dd></dl>
    <pre>{{.ParametersJSON}}</pre>
  </section>

  <section class="panel denial">
    <h2>Denial location</h2>
    {{with .Case.Denial}}
    <dl>
      <dt>code</dt><dd>{{.Code}}</dd>
      <dt>location</dt><dd><code>{{.Location}}</code></dd>
      <dt>message</dt><dd>{{.Message}}</dd>
    </dl>
    {{else}}
    <p>No denial was recorded.</p>
    {{end}}
  </section>

  <section class="panel">
    <h2>Trace</h2>
    <table>
      <thead><tr><th>#</th><th>type</th><th>actor</th><th>summary</th><th>location</th></tr></thead>
      <tbody>
      {{range .Case.Events}}
        <tr>
          <td>{{.Seq}}</td>
          <td>{{.Type}}</td>
          <td>{{.Actor}}</td>
          <td>{{.Summary}}</td>
          <td>{{with .Denial}}<code>{{.Location}}</code>{{end}}</td>
        </tr>
      {{end}}
      </tbody>
    </table>
  </section>

  <section class="panel">
    <h2>Final answer</h2>
    <pre>{{.Case.FinalAnswer}}</pre>
  </section>
</main>
</body>
</html>
`

type trajectoryPageData struct {
	Case           CaseResult
	ParametersJSON string
	GeneratedAt    string
}

func WriteTrajectoryPage(path string, caseResult CaseResult) error {
	parameters, err := json.MarshalIndent(caseResult.Parameters, "", "  ")
	if err != nil {
		return fmt.Errorf("encode parameters for trajectory page: %w", err)
	}
	data := trajectoryPageData{
		Case:           caseResult,
		ParametersJSON: string(parameters),
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
	}

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create trajectory page %q: %w", path, err)
	}

	page := template.Must(template.New("trajectory").Parse(trajectoryPageTemplate))
	if err := page.Execute(file, data); err != nil {
		_ = file.Close()
		return fmt.Errorf("write trajectory page %q: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close trajectory page %q: %w", path, err)
	}
	return nil
}
