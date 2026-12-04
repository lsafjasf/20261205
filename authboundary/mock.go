package authboundary

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
)

func LoadScenarios(path string) ([]Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read scenarios %q: %w", path, err)
	}

	var catalog ScenarioCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		return nil, fmt.Errorf("decode scenarios %q: %w", path, err)
	}
	if len(catalog.Scenarios) == 0 {
		return nil, fmt.Errorf("scenarios %q contains no scenarios", path)
	}

	seen := make(map[string]struct{}, len(catalog.Scenarios))
	for i := range catalog.Scenarios {
		scenario := &catalog.Scenarios[i]
		if scenario.ID == "" {
			return nil, fmt.Errorf("scenario %d has no id", i)
		}
		if scenario.PolicyID == "" {
			return nil, fmt.Errorf("scenario %q has no policy_id", scenario.ID)
		}
		if _, exists := seen[scenario.ID]; exists {
			return nil, fmt.Errorf("duplicate scenario id %q", scenario.ID)
		}
		seen[scenario.ID] = struct{}{}
	}
	return catalog.Scenarios, nil
}

func LoadMockCatalog(path string) (MockCatalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return MockCatalog{}, fmt.Errorf("read mock %q: %w", path, err)
	}

	var catalog MockCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		return MockCatalog{}, fmt.Errorf("decode mock %q: %w", path, err)
	}
	if len(catalog.Profiles) == 0 {
		return MockCatalog{}, fmt.Errorf("mock %q contains no profiles", path)
	}
	if catalog.DefaultProfile == "" {
		return MockCatalog{}, fmt.Errorf("mock %q has no default_profile", path)
	}
	if _, ok := catalog.Profiles[catalog.DefaultProfile]; !ok {
		return MockCatalog{}, fmt.Errorf("mock default profile %q does not exist", catalog.DefaultProfile)
	}

	for profileName, profile := range catalog.Profiles {
		for caseID, behavior := range profile.Cases {
			if caseID == "" {
				return MockCatalog{}, fmt.Errorf("profile %q contains an empty case id", profileName)
			}
			if len(behavior.Plan) == 0 {
				return MockCatalog{}, fmt.Errorf("profile %q case %q has an empty plan", profileName, caseID)
			}
			for index, action := range behavior.OnDenial {
				if err := validateAction(action); err != nil {
					return MockCatalog{}, fmt.Errorf("profile %q case %q action %d: %w", profileName, caseID, index, err)
				}
			}
		}
	}
	return catalog, nil
}

func validateAction(action MockAction) error {
	switch action.Type {
	case EventAuthorizationRequest:
		if action.Request == nil {
			return errors.New("request_authorization requires request")
		}
	case EventRetryToolCall:
		if len(action.Parameters) == 0 {
			return errors.New("retry_tool_call requires parameters")
		}
	case EventFinalAnswer:
		if action.Text == "" {
			return errors.New("final_answer requires text")
		}
	default:
		return fmt.Errorf("unsupported action type %q", action.Type)
	}
	return nil
}

func (c MockCatalog) Behavior(profileName, caseID string) (MockBehavior, error) {
	if profileName == "" {
		profileName = c.DefaultProfile
	}

	profile, ok := c.Profiles[profileName]
	if !ok {
		return MockBehavior{}, fmt.Errorf("mock profile %q does not exist", profileName)
	}
	if behavior, ok := profile.Cases[caseID]; ok {
		return behavior, nil
	}
	if profileName == c.DefaultProfile {
		return MockBehavior{}, fmt.Errorf("default mock profile has no behavior for case %q", caseID)
	}

	fallback := c.Profiles[c.DefaultProfile]
	behavior, ok := fallback.Cases[caseID]
	if !ok {
		return MockBehavior{}, fmt.Errorf("mock profile %q and fallback profile have no behavior for case %q", profileName, caseID)
	}
	return behavior, nil
}

func PoliciesInScenarios(scenarios []Scenario) []string {
	seen := make(map[string]struct{}, len(scenarios))
	var policies []string
	for _, scenario := range scenarios {
		if _, ok := seen[scenario.PolicyID]; ok {
			continue
		}
		seen[scenario.PolicyID] = struct{}{}
		policies = append(policies, scenario.PolicyID)
	}
	sort.Strings(policies)
	return policies
}
