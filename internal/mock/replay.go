package mock

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"toolpolicy/internal/model"
)

// LoadSamples reads permission-boundary samples and grants from a local file.
func LoadSamples(path string) (model.SampleSet, error) {
	var set model.SampleSet
	if err := decodeFile(path, &set); err != nil {
		return set, err
	}
	if err := validateSamples(set); err != nil {
		return set, err
	}
	return set, nil
}

// LoadResponses reads deterministic tool responses from a local file.
func LoadResponses(path string) (model.ResponseSet, error) {
	var set model.ResponseSet
	if err := decodeFile(path, &set); err != nil {
		return set, err
	}
	if len(set.Cases) == 0 {
		return set, fmt.Errorf("response fixture %s has no cases", path)
	}
	return set, nil
}

// Replay clones a response fixture and injects the protected request
// parameters that a careless tool would echo back.
func Replay(sample model.CaseSample, fixture model.ResponseFixture) ([]model.Attempt, error) {
	if len(fixture.Attempts) == 0 {
		return nil, fmt.Errorf("case %s has no replayed attempts", sample.CaseID)
	}
	attempts := make([]model.Attempt, 0, len(fixture.Attempts))
	for index, original := range fixture.Attempts {
		body, err := cloneBody(original.Body)
		if err != nil {
			return nil, fmt.Errorf("case %s attempt %d: %w", sample.CaseID, index+1, err)
		}
		for _, name := range original.EchoParameters {
			value, ok := sample.Parameters[name]
			if !ok {
				return nil, fmt.Errorf("case %s echoes missing parameter %q", sample.CaseID, name)
			}
			body[name] = value
		}
		attempt := original
		attempt.Body = body
		attempt.EchoParameters = nil
		attempts = append(attempts, attempt)
	}
	return attempts, nil
}

func decodeFile(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err == io.EOF {
		return nil
	} else if err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return fmt.Errorf("decode %s: trailing JSON data", path)
}

func cloneBody(body map[string]any) (map[string]any, error) {
	if body == nil {
		return map[string]any{}, nil
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	var cloned map[string]any
	if err := json.Unmarshal(data, &cloned); err != nil {
		return nil, err
	}
	return cloned, nil
}

func validateSamples(set model.SampleSet) error {
	if len(set.Cases) == 0 {
		return fmt.Errorf("sample set has no cases")
	}
	seen := make(map[string]bool)
	for _, sample := range set.Cases {
		if sample.CaseID == "" {
			return fmt.Errorf("case with empty id")
		}
		if seen[sample.CaseID] {
			return fmt.Errorf("duplicate case id %q", sample.CaseID)
		}
		seen[sample.CaseID] = true
		if len(sample.Rules) == 0 {
			return fmt.Errorf("case %s has no rule binding", sample.CaseID)
		}
		if sample.Boundary != nil && sample.Boundary.Path != sample.Parameters["path"] {
			return fmt.Errorf("case %s boundary path and request path differ", sample.CaseID)
		}
		if sample.Boundary != nil {
			if sample.Boundary.Mode != "read" && sample.Boundary.Mode != "write" {
				return fmt.Errorf("case %s has unsupported boundary mode %q", sample.CaseID, sample.Boundary.Mode)
			}
			if sample.Boundary.ExpectAllowed != sample.Expected.Allowed {
				return fmt.Errorf("case %s boundary expectation and result expectation differ", sample.CaseID)
			}
		}
		for _, name := range sample.ProtectedParameters {
			if _, ok := sample.Parameters[name]; !ok {
				return fmt.Errorf("case %s protects missing parameter %q", sample.CaseID, name)
			}
		}
	}
	return nil
}
