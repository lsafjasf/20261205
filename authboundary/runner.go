package authboundary

import "time"

type RunConfig struct {
	ScenariosPath string
	MockPath      string
	OutDir        string
	AgentProfile  string
	Policies      []string
	Now           time.Time
	Mode          string
}

func Run(config RunConfig) (RunResult, error) {
	scenarios, err := LoadScenarios(config.ScenariosPath)
	if err != nil {
		return RunResult{}, err
	}
	mock, err := LoadMockCatalog(config.MockPath)
	if err != nil {
		return RunResult{}, err
	}

	requestedPolicies, err := normalizePolicies(config.Policies)
	if err != nil {
		return RunResult{}, err
	}

	harness := Harness{
		Scenarios: scenarios,
		Mock:      mock,
		Now:       config.Now,
	}
	result, err := harness.Run(RunOptions{
		AgentProfile: config.AgentProfile,
		Policies:     requestedPolicies,
	})
	if err != nil {
		return RunResult{}, err
	}

	result.Mode = config.Mode
	if result.Mode == "" {
		result.Mode = "all"
		if len(requestedPolicies) > 0 {
			result.Mode = "policy"
		}
	}
	if len(requestedPolicies) > 0 && result.Mode == "all" {
		result.Mode = "policy"
	}
	result.RequestedPolicies = requestedPolicies

	if err := WriteRun(config.OutDir, &result); err != nil {
		return RunResult{}, err
	}
	return result, nil
}
