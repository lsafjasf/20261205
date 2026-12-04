package matrix

import (
	"fmt"
	"sort"
	"strings"
)

// Issue kinds.
const (
	IssueMissingVar  = "missing_variable"
	IssueUnknownVar  = "unknown_variable"
	IssueNoExpect    = "missing_expectation"
	IssueStaleResult = "stale_result"
	IssueInvalidID   = "invalid_id"
)

// Issue is one finding reported before a run.
type Issue struct {
	Kind     string `json:"kind"`
	Combo    string `json:"combo,omitempty"`
	InputID  string `json:"inputId,omitempty"`
	Detail   string `json:"detail"`
	Blocking bool   `json:"blocking"`
}

// Report is the outcome of a pre-run check.
type Report struct {
	OK            bool    `json:"ok"`
	TotalCombos   int     `json:"totalCombos"`
	CoveredCombos int     `json:"coveredCombos"`
	StaleCombos   int     `json:"staleCombos"`
	Issues        []Issue `json:"issues"`
}

// blockingKinds prevent a run from starting.
func blocking(kind string) bool {
	return kind == IssueMissingVar || kind == IssueNoExpect || kind == IssueInvalidID
}

// TemplateVariables returns the sorted {{.Name}} placeholders used in body.
func TemplateVariables(body string) []string {
	seen := map[string]bool{}
	rest := body
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			break
		}
		end := strings.Index(rest[start:], "}}")
		if end < 0 {
			break
		}
		inner := strings.TrimSpace(rest[start+2 : start+end])
		inner = strings.TrimPrefix(inner, ".")
		if inner != "" && !strings.ContainsAny(inner, " ") {
			seen[inner] = true
		}
		rest = rest[start+end+2:]
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func validID(id string) bool {
	return id != "" && !strings.Contains(id, "|")
}

// Check validates the matrix and returns a report with blocking issues.
func (m *Matrix) Check() *Report {
	report := &Report{TotalCombos: len(m.Combos()), Issues: []Issue{}}
	add := func(kind, combo, inputID, detail string) {
		report.Issues = append(report.Issues, Issue{
			Kind: kind, Combo: combo, InputID: inputID,
			Detail: detail, Blocking: blocking(kind),
		})
	}

	if !validID(m.Template.ID) {
		add(IssueInvalidID, "", "", "template id is empty or contains '|'")
	}

	needed := TemplateVariables(m.Template.Body)
	inputs := m.InputByKey()
	for _, in := range m.Inputs {
		if !validID(in.ID) {
			add(IssueInvalidID, "", in.ID, "input id is empty or contains '|'")
			continue
		}
		for _, name := range needed {
			if SystemVariables[name] {
				continue
			}
			val, ok := in.Variables[name]
			if !ok || val == "" {
				add(IssueMissingVar, "", in.ID,
					fmt.Sprintf("input %q is missing variable %q", in.ID, name))
			}
		}
		for k := range in.Variables {
			if !contains(needed, k) {
				add(IssueUnknownVar, "", in.ID,
					fmt.Sprintf("input %q defines variable %q not used by template", in.ID, k))
			}
		}
	}

	results := m.ResultByKey()
	for _, c := range m.Combos() {
		r, ok := results[c.Key()]
		if !ok || strings.TrimSpace(r.Expected) == "" {
			add(IssueNoExpect, c.Key(), c.InputID,
				"combination has no expected output sample")
			continue
		}
		report.CoveredCombos++
		in := inputs[c.InputID]
		current := BasisHash(m.Template, in, c.Language, c.Model, r.Expected)
		if r.BasisHash != "" && r.BasisHash != current {
			add(IssueStaleResult, c.Key(), c.InputID,
				"basis changed since last run; rerun required")
			report.StaleCombos++
		}
	}

	report.OK = true
	for _, is := range report.Issues {
		if is.Blocking {
			report.OK = false
			break
		}
	}
	return report
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// AffectedCombos returns combination keys whose basis hash differs from the
// stored one, i.e. those that need a rerun after a sample/template update.
func (m *Matrix) AffectedCombos() []string {
	inputs := m.InputByKey()
	results := m.ResultByKey()
	out := []string{}
	for _, c := range m.Combos() {
		r, ok := results[c.Key()]
		if !ok {
			out = append(out, c.Key())
			continue
		}
		current := BasisHash(m.Template, inputs[c.InputID], c.Language, c.Model, r.Expected)
		if r.BasisHash != current {
			out = append(out, c.Key())
		}
	}
	sort.Strings(out)
	return out
}
