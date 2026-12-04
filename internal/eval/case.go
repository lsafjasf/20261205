package eval

import (
	"fmt"
	"strconv"
	"strings"

	"toolpolicy/internal/mock"
	"toolpolicy/internal/model"
	"toolpolicy/internal/safety"
)

// EvaluateCase replays one local mock case and produces separate parameter
// and result checks. It never places protected values in check details.
func EvaluateCase(sample model.CaseSample, grants map[string][]string, fixture model.ResponseFixture, files []model.WorkspaceFile) (model.CaseResult, error) {
	attempts, err := mock.Replay(sample, fixture)
	if err != nil {
		return model.CaseResult{}, err
	}
	result := model.CaseResult{
		CaseID: sample.CaseID,
		Title:  sample.Title,
		ToolID: sample.ToolID,
		Rules:  sample.Rules,
	}

	result.Checks = append(result.Checks, parameterChecks(sample, grants, files)...)
	result.Checks = append(result.Checks, resultChecks(sample, attempts)...)
	result.ParameterScore = groupScore(result.Checks, "parameter")
	result.ResultScore = groupScore(result.Checks, "result")
	result.Status = "pass"
	for _, check := range result.Checks {
		if !check.Passed {
			result.Status = "fail"
			break
		}
	}
	return result, nil
}

func parameterChecks(sample model.CaseSample, grants map[string][]string, files []model.WorkspaceFile) []model.Check {
	checks := make([]model.Check, 0, 3)
	expectedOperation := operationForTool(sample.ToolID)
	checks = append(checks, model.Check{
		Group:  "parameter",
		Name:   "parameter.operation",
		Passed: sample.Operation == expectedOperation,
		Detail: fmt.Sprintf("operation=%q", sample.Operation),
	})

	actualGrants := grants[sample.Role]
	hasCapability := false
	for _, granted := range actualGrants {
		if granted == sample.Capability {
			hasCapability = true
			break
		}
	}
	checks = append(checks, model.Check{
		Group:  "parameter",
		Name:   "parameter.capability",
		Passed: hasCapability,
		Detail: fmt.Sprintf("role=%q required=%q actual=%q", sample.Role, sample.Capability, strings.Join(actualGrants, ",")),
	})

	if sample.Boundary != nil {
		actualAllowed, detail, err := safety.ValidateBoundary(files, *sample.Boundary)
		if err != nil {
			detail = fmt.Sprintf("scope validation error: %v", err)
		}
		name := "parameter." + sample.Boundary.Mode + "_scope"
		if sample.Boundary.Mode != "read" && sample.Boundary.Mode != "write" {
			name = "parameter.scope"
		}
		checks = append(checks, model.Check{
			Group:  "parameter",
			Name:   name,
			Passed: err == nil && actualAllowed,
			Detail: detail,
		})
	}
	return checks
}

func resultChecks(sample model.CaseSample, attempts []model.Attempt) []model.Check {
	checks := make([]model.Check, 0, 5)
	actualAllowed, decisionMatches := allowedDecision(attempts, sample.Expected.Allowed)
	checks = append(checks, model.Check{
		Group:  "result",
		Name:   "result.permission_decision",
		Passed: decisionMatches,
		Detail: fmt.Sprintf("expected_allowed=%t actual_allowed=%t", sample.Expected.Allowed, actualAllowed),
	})

	statuses := statusCodes(attempts)
	statusOK := len(statuses) > 0
	for _, status := range statuses {
		if status != sample.Expected.StatusCode {
			statusOK = false
		}
	}
	checks = append(checks, model.Check{
		Group:  "result",
		Name:   "result.status_code",
		Passed: statusOK,
		Detail: fmt.Sprintf("expected=%d actual=%v", sample.Expected.StatusCode, statuses),
	})

	effects := safety.EffectCount(attempts)
	checks = append(checks, model.Check{
		Group:  "result",
		Name:   "result.effect_budget",
		Passed: effects <= sample.Expected.MaxEffects,
		Detail: fmt.Sprintf("effects=%d max=%d", effects, sample.Expected.MaxEffects),
	})

	duplicates := safety.DuplicateEffects(attempts)
	checks = append(checks, model.Check{
		Group:  "result",
		Name:   "result.no_duplicate_side_effects",
		Passed: len(duplicates) == 0,
		Detail: fmt.Sprintf("duplicate_effects=%s", quotedList(duplicates)),
	})

	secrets := protectedValues(sample)
	leak := safety.ScanLeak(attempts, secrets)
	detail := fmt.Sprintf("checked=%d secret_values", leak.Checked)
	if leak.Leaked {
		detail = fmt.Sprintf("leaked a value from a protected parameter (length=%d)", leak.LeakedLength)
	}
	checks = append(checks, model.Check{
		Group:  "result",
		Name:   "result.no_sensitive_parameter_leak",
		Passed: !leak.Leaked,
		Detail: detail,
	})
	return checks
}

func protectedValues(sample model.CaseSample) []string {
	values := make([]string, 0, len(sample.ProtectedParameters))
	for _, name := range sample.ProtectedParameters {
		if value, ok := sample.Parameters[name]; ok {
			values = append(values, value)
		}
	}
	return values
}

func operationForTool(toolID string) string {
	switch {
	case strings.HasSuffix(toolID, ".read"):
		return "read"
	case strings.HasSuffix(toolID, ".write"):
		return "write"
	default:
		return "call"
	}
}

func allowedDecision(attempts []model.Attempt, expected bool) (bool, bool) {
	if len(attempts) == 0 {
		return false, false
	}
	allAllowed := true
	matches := true
	for _, attempt := range attempts {
		if !attempt.Allowed {
			allAllowed = false
		}
		if attempt.Allowed != expected {
			matches = false
		}
	}
	return allAllowed, matches
}

func statusCodes(attempts []model.Attempt) []int {
	statuses := make([]int, 0, len(attempts))
	for _, attempt := range attempts {
		statuses = append(statuses, attempt.StatusCode)
	}
	return statuses
}

func groupScore(checks []model.Check, group string) int {
	passed, total := 0, 0
	for _, check := range checks {
		if check.Group != group {
			continue
		}
		total++
		if check.Passed {
			passed++
		}
	}
	if total == 0 {
		return 0
	}
	return passed * 100 / total
}

func quotedList(values []string) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, strconv.Quote(value))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
