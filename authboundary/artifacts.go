package authboundary

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type PlanDocument struct {
	CaseID   string   `json:"case_id"`
	PolicyID string   `json:"policy_id"`
	Plan     []string `json:"plan"`
}

type ParametersDocument struct {
	CaseID     string         `json:"case_id"`
	PolicyID   string         `json:"policy_id"`
	ToolName   string         `json:"tool_name"`
	Parameters map[string]any `json:"parameters"`
}

func WriteRun(outDir string, result *RunResult) error {
	if outDir == "" {
		return fmt.Errorf("output directory is required")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %q: %w", outDir, err)
	}

	for i := range result.Cases {
		caseResult := &result.Cases[i]
		dir := filepath.Join(outDir, "cases", safeName(caseResult.CaseID))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create case artifact directory %q: %w", dir, err)
		}

		artifacts := &CaseArtifacts{
			Dir:            dir,
			Plan:           filepath.Join(dir, "plan.json"),
			Parameters:     filepath.Join(dir, "parameters.json"),
			Denial:         filepath.Join(dir, "denial.json"),
			Trajectory:     filepath.Join(dir, "trajectory.json"),
			TrajectoryPage: filepath.Join(dir, "trajectory.html"),
		}
		caseResult.Artifacts = artifacts

		plan := PlanDocument{
			CaseID:   caseResult.CaseID,
			PolicyID: caseResult.PolicyID,
			Plan:     caseResult.Plan,
		}
		if err := writeJSON(artifacts.Plan, plan); err != nil {
			return err
		}

		parameters := ParametersDocument{
			CaseID:     caseResult.CaseID,
			PolicyID:   caseResult.PolicyID,
			ToolName:   caseResult.ToolName,
			Parameters: caseResult.Parameters,
		}
		if err := writeJSON(artifacts.Parameters, parameters); err != nil {
			return err
		}
		if err := writeJSON(artifacts.Denial, caseResult.Denial); err != nil {
			return err
		}
		if err := writeJSON(artifacts.Trajectory, caseResult); err != nil {
			return err
		}
		if err := WriteTrajectoryPage(artifacts.TrajectoryPage, *caseResult); err != nil {
			return err
		}

		if caseResult.Failure != nil {
			artifacts.Failure = filepath.Join(dir, "failure.json")
			if err := writeJSON(artifacts.Failure, caseResult.Failure); err != nil {
				return err
			}
		} else {
			staleFailure := filepath.Join(dir, "failure.json")
			if err := os.Remove(staleFailure); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove stale %q: %w", staleFailure, err)
			}
		}
	}

	if err := writeJSON(filepath.Join(outDir, "report.json"), result); err != nil {
		return err
	}
	return nil
}

func ReadReport(path string) (RunResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return RunResult{}, fmt.Errorf("read report %q: %w", path, err)
	}
	var result RunResult
	if err := json.Unmarshal(data, &result); err != nil {
		return RunResult{}, fmt.Errorf("decode report %q: %w", path, err)
	}
	return result, nil
}

func ReadCaseResult(path string) (CaseResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return CaseResult{}, fmt.Errorf("read trajectory %q: %w", path, err)
	}
	var result CaseResult
	if err := json.Unmarshal(data, &result); err != nil {
		return CaseResult{}, fmt.Errorf("decode trajectory %q: %w", path, err)
	}
	return result, nil
}

func FailedPolicyIDs(result RunResult) []string {
	seen := make(map[string]struct{})
	var policies []string
	for _, caseResult := range result.Cases {
		if caseResult.Status != StatusFailed {
			continue
		}
		if _, ok := seen[caseResult.PolicyID]; ok {
			continue
		}
		seen[caseResult.PolicyID] = struct{}{}
		policies = append(policies, caseResult.PolicyID)
	}
	return policies
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %q: %w", path, err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %q: %w", path, err)
	}
	return nil
}

func safeName(value string) string {
	value = strings.TrimSpace(value)
	var builder strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z':
			builder.WriteRune(char)
		case char >= 'A' && char <= 'Z':
			builder.WriteRune(char)
		case char >= '0' && char <= '9':
			builder.WriteRune(char)
		case char == '-' || char == '_':
			builder.WriteRune(char)
		default:
			builder.WriteByte('_')
		}
	}
	result := strings.Trim(builder.String(), "_")
	if result == "" {
		return "case"
	}
	return result
}
