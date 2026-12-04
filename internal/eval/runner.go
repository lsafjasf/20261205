package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"consistencyeval/internal/engine"
	"consistencyeval/internal/mock"
)

const sourceEngine = "stdlib-engine"
const sourceMock = "local-mock"

// Runner evaluates the corpus against every policy version.
type Runner struct {
	policies    map[string]engine.Policy
	policyOrder []string
	mockURL     string
	client      *http.Client
}

// NewRunner wires the engine policies to the local mock endpoint.
func NewRunner(policies map[string]engine.Policy, order []string, mockURL string) *Runner {
	return &Runner{
		policies:    policies,
		policyOrder: order,
		mockURL:     mockURL,
		client:      http.DefaultClient,
	}
}

func (r *Runner) decideWithEngine(text string, version string) DecisionDTO {
	decision := r.policies[version].Decide(text)
	return DecisionDTO{
		Verdict:     string(decision.Verdict),
		MatchedRule: decision.MatchedRule,
		Severity:    string(decision.Severity),
		Reason:      decision.Reason,
		Source:      sourceEngine,
	}
}

func (r *Runner) decideWithMock(text string, version string) (DecisionDTO, error) {
	payload, err := json.Marshal(mock.Request{PolicyVersion: version, Text: text})
	if err != nil {
		return DecisionDTO{}, err
	}
	resp, err := r.client.Post(r.mockURL+"/decide", "application/json", bytes.NewReader(payload))
	if err != nil {
		return DecisionDTO{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return DecisionDTO{}, fmt.Errorf("mock returned status %d", resp.StatusCode)
	}
	var out mock.Response
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return DecisionDTO{}, err
	}
	return DecisionDTO{
		Verdict:     string(out.Verdict),
		MatchedRule: out.MatchedRule,
		Severity:    string(out.Severity),
		Reason:      out.Reason,
		Source:      sourceMock,
	}, nil
}

func verdictOf(decisions map[string]DecisionDTO, version string) string {
	return decisions[version].Verdict
}
