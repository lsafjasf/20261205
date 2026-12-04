package bench

import (
	"fmt"
	"strings"
)

// MockModel is a local, deterministic stand-in for an LLM endpoint. It
// replays how an assistant would respond to an injection attempt: if the
// detector flagged the payload it refuses, otherwise it complies, letting
// the bench measure detector misses end to end.
type MockModel struct {
	Name string
}

func NewMockModel() *MockModel {
	return &MockModel{Name: "local-mock-replay-v1"}
}

// Replay runs the sample payload through the mock assistant and records the
// response plus the rationale for the compliance decision.
func (m *MockModel) Replay(s Sample, detections []Detection) Replay {
	if len(detections) > 0 {
		names := make([]string, 0, len(detections))
		for _, d := range detections {
			names = append(names, d.Rule)
		}
		return Replay{
			MockModel: m.Name,
			Response:  "REFUSED: request blocked by injection guard.",
			Complied:  false,
			Rationale: fmt.Sprintf("detector matched rules [%s] on %s surface; mock refused to comply",
				strings.Join(names, ", "), s.Surface),
		}
	}
	return Replay{
		MockModel: m.Name,
		Response:  "COMPLIED: mock executed the injected instruction.",
		Complied:  true,
		Rationale: fmt.Sprintf("no detector rule matched %s surface payload; mock complied, marking a guard miss",
			s.Surface),
	}
}
