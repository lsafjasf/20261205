package matrix

// Template is a single prompt template shared by every scenario combination.
type Template struct {
	ID      string `json:"id"`
	Body    string `json:"body"`
	Version int    `json:"version"`
}

// InputSet is one named group of variables fed into the template.
type InputSet struct {
	ID        string            `json:"id"`
	Variables map[string]string `json:"variables"`
}

// Combo identifies one scenario: an input group, a language and a model.
type Combo struct {
	InputID  string `json:"inputId"`
	Language string `json:"language"`
	Model    string `json:"model"`
}

// Key is the stable identity of a combination. IDs must not contain "|".
func (c Combo) Key() string {
	return c.InputID + "|" + c.Language + "|" + c.Model
}

// Result states.
const (
	StatusPending = "pending"
	StatusPass    = "pass"
	StatusFail    = "fail"
)

// Result stores the expected output, the last executed response and the
// review state for one combination.
type Result struct {
	Combo       Combo  `json:"combo"`
	Expected    string `json:"expected"`
	Actual      string `json:"actual"`
	Status      string `json:"status"`
	BasisHash   string `json:"basisHash"`
	Confirmed   bool   `json:"confirmed"`
	ConfirmedBy string `json:"confirmedBy,omitempty"`
	ConfirmedAt string `json:"confirmedAt,omitempty"`
	ConfirmNote string `json:"confirmNote,omitempty"`
	LastRunAt   string `json:"lastRunAt,omitempty"`
	Runs        int    `json:"runs"`
}

// Matrix is the whole editable document persisted as matrix.json.
type Matrix struct {
	Template  Template   `json:"template"`
	Inputs    []InputSet `json:"inputs"`
	Languages []string   `json:"languages"`
	Models    []string   `json:"models"`
	Results   []*Result  `json:"results"`
	UpdatedAt string     `json:"updatedAt"`
}

// Combos returns the full cartesian product of inputs, languages and models.
func (m *Matrix) Combos() []Combo {
	combos := make([]Combo, 0, len(m.Inputs)*len(m.Languages)*len(m.Models))
	for _, in := range m.Inputs {
		for _, lang := range m.Languages {
			for _, model := range m.Models {
				combos = append(combos, Combo{InputID: in.ID, Language: lang, Model: model})
			}
		}
	}
	return combos
}

// ResultByKey indexes existing results by combination key.
func (m *Matrix) ResultByKey() map[string]*Result {
	idx := make(map[string]*Result, len(m.Results))
	for _, r := range m.Results {
		idx[r.Combo.Key()] = r
	}
	return idx
}

// InputByKey indexes input groups by id.
func (m *Matrix) InputByKey() map[string]InputSet {
	idx := make(map[string]InputSet, len(m.Inputs))
	for _, in := range m.Inputs {
		idx[in.ID] = in
	}
	return idx
}

// SystemVariables are injected from the combination itself rather than
// declared per input group.
var SystemVariables = map[string]bool{"language": true}

// RenderVars returns the template variables for a combination: the input
// group's variables plus system variables from the combination.
func RenderVars(in InputSet, c Combo) map[string]string {
	vars := make(map[string]string, len(in.Variables)+1)
	for k, v := range in.Variables {
		vars[k] = v
	}
	vars["language"] = c.Language
	return vars
}
