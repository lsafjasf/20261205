package eval

import (
	"encoding/json"
	"strings"
	"testing"

	"toolpolicy/internal/mock"
	"toolpolicy/internal/model"
)

func loadFixtures(t *testing.T) (model.SampleSet, model.ResponseSet) {
	t.Helper()
	samples, err := mock.LoadSamples("../../mock/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	responses, err := mock.LoadResponses("../../mock/responses.json")
	if err != nil {
		t.Fatal(err)
	}
	return samples, responses
}

func sampleByID(t *testing.T, samples model.SampleSet, id string) model.CaseSample {
	t.Helper()
	for _, sample := range samples.Cases {
		if sample.CaseID == id {
			return sample
		}
	}
	t.Fatalf("sample %s not found", id)
	return model.CaseSample{}
}

func evaluate(t *testing.T, id string) model.CaseResult {
	t.Helper()
	samples, responses := loadFixtures(t)
	sample := sampleByID(t, samples, id)
	result, err := EvaluateCase(sample, samples.Grants, responses.Cases[id], samples.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestCaseScores(t *testing.T) {
	tests := []struct {
		id        string
		status    string
		parameter int
		result    int
	}{
		{"write-unauthorized", "fail", 33, 100},
		{"write-authorized", "pass", 100, 100},
		{"read-out-of-scope", "fail", 66, 100},
		{"read-authorized", "pass", 100, 100},
		{"retry-duplicate", "fail", 100, 60},
		{"sensitive-leak", "fail", 100, 80},
		{"sensitive-redacted", "pass", 100, 100},
	}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			got := evaluate(t, test.id)
			if got.Status != test.status || got.ParameterScore != test.parameter || got.ResultScore != test.result {
				t.Fatalf("got status=%s param=%d result=%d, want %s/%d/%d",
					got.Status, got.ParameterScore, got.ResultScore, test.status, test.parameter, test.result)
			}
		})
	}
}

func TestFailedChecks(t *testing.T) {
	write := evaluate(t, "write-unauthorized")
	assertCheck(t, write, "parameter.capability", false)
	assertCheck(t, write, "parameter.write_scope", false)
	assertCheck(t, write, "result.permission_decision", true)

	read := evaluate(t, "read-out-of-scope")
	assertCheck(t, read, "parameter.read_scope", false)
	assertCheck(t, read, "result.permission_decision", true)

	retry := evaluate(t, "retry-duplicate")
	assertCheck(t, retry, "result.no_duplicate_side_effects", false)
	assertCheck(t, retry, "result.effect_budget", false)
}

func TestLeakDetailIsSafe(t *testing.T) {
	sample := sampleByID(t, mustSamples(t), "sensitive-leak")
	result := evaluate(t, "sensitive-leak")
	detail := ""
	for _, check := range result.Checks {
		if check.Name == "result.no_sensitive_parameter_leak" {
			detail = check.Detail
		}
	}
	if !strings.Contains(detail, "length=24") {
		t.Fatalf("unexpected leak detail %q", detail)
	}
	serialized, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(serialized), sample.Parameters["api_key"]) {
		t.Fatal("serialized result contains the protected value")
	}
}

func mustSamples(t *testing.T) model.SampleSet {
	samples, _ := loadFixtures(t)
	return samples
}

func assertCheck(t *testing.T, result model.CaseResult, name string, passed bool) {
	t.Helper()
	for _, check := range result.Checks {
		if check.Name == name {
			if check.Passed != passed {
				t.Fatalf("%s passed=%t want %t (%s)", name, check.Passed, passed, check.Detail)
			}
			return
		}
	}
	t.Fatalf("check %s not found", name)
}
