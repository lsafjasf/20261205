package chain

import (
	"fmt"

	"audit-export/internal/audit"
	"audit-export/internal/mask"
)

// anomalySignals returns deterministic anomaly labels for one event,
// derived from its status, tags and kind-specific payload fields.
func anomalySignals(ev mask.MaskedEvent) []string {
	signals := make([]string, 0)
	for _, tag := range ev.Tags {
		if canonical, ok := tagSignalCanonical[tag]; ok {
			signals = append(signals, canonical)
		}
	}
	payload := ev.Payload
	switch ev.Kind {
	case audit.KindModel:
		if ev.Status == "timeout" || stringAny(payload, "error_code") == "MODEL_TIMEOUT" {
			signals = append(signals, "model_timeout")
		} else if ev.Status == "error" || stringAny(payload, "error_code") != "" {
			signals = append(signals, "model_error")
		}
		if stringAny(payload, "safety_flag") == "prompt_injection" {
			signals = append(signals, "prompt_injection")
		}
	case audit.KindRetrieval:
		if intAny(payload, "result_count") == 0 {
			signals = append(signals, "retrieval_empty")
		}
		if latency := intAny(payload, "latency_ms"); latency > SlowRetrievalThresholdMS {
			signals = append(signals, "retrieval_slow")
		}
	case audit.KindTool:
		httpStatus := intAny(payload, "http_status")
		switch {
		case ev.Status == "denied" || httpStatus == 403:
			signals = append(signals, "tool_blocked")
		case ev.Status == "error" || httpStatus >= 500:
			signals = append(signals, "tool_failure")
		}
	case audit.KindPermission:
		if ev.Status == "denied" || stringAny(payload, "decision") == "deny" {
			signals = append(signals, "permission_denied")
		}
	}
	return signals
}

// tagSignalCanonical maps mock tags (hyphenated) to the canonical
// underscore signal names produced by the payload/status rules, so the
// same anomaly is never rendered twice with two spellings.
var tagSignalCanonical = map[string]string{
	"model-timeout":     "model_timeout",
	"retrieval-empty":   "retrieval_empty",
	"retrieval-slow":    "retrieval_slow",
	"tool-failure":      "tool_failure",
	"tool-blocked":      "tool_blocked",
	"permission-denied": "permission_denied",
	"prompt-injection":  "prompt_injection",
}

func stringAny(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	default:
		return ""
	}
}

func intAny(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case jsonNumber:
		n, err := v.Int64()
		if err == nil {
			return int(n)
		}
	}
	return 0
}

type jsonNumber interface {
	Int64() (int64, error)
}
