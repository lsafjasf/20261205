package retention

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Kind identifies the class of AI data governed by a retention period.
type Kind string

const (
	KindSession    Kind = "session"
	KindPrompt     Kind = "prompt"
	KindAttachment Kind = "attachment"
	KindEvalSample Kind = "eval_sample"
)

var allKinds = []Kind{KindSession, KindPrompt, KindAttachment, KindEvalSample}

// Policy contains the independent retention periods and cleanup batch size.
// Durations are expressed in days so the JSON policy stays easy to review.
type Policy struct {
	SessionDays    int `json:"session_days"`
	PromptDays     int `json:"prompt_days"`
	AttachmentDays int `json:"attachment_days"`
	EvalSampleDays int `json:"eval_sample_days"`
	BatchSize      int `json:"batch_size"`
}

// DefaultPolicy keeps prompts longer than attachments, while sessions and
// evaluation samples have their own independent windows.
func DefaultPolicy() Policy {
	return Policy{
		SessionDays:    90,
		PromptDays:     30,
		AttachmentDays: 7,
		EvalSampleDays: 180,
		BatchSize:      25,
	}
}

func (p Policy) Validate() error {
	values := []struct {
		name  string
		value int
	}{
		{"session_days", p.SessionDays},
		{"prompt_days", p.PromptDays},
		{"attachment_days", p.AttachmentDays},
		{"eval_sample_days", p.EvalSampleDays},
		{"batch_size", p.BatchSize},
	}
	for _, item := range values {
		if item.value <= 0 {
			return fmt.Errorf("%s must be greater than zero", item.name)
		}
	}
	if p.BatchSize > 500 {
		return errors.New("batch_size must not exceed 500")
	}
	return nil
}

func (p Policy) DaysFor(kind Kind) (int, error) {
	switch kind {
	case KindSession:
		return p.SessionDays, nil
	case KindPrompt:
		return p.PromptDays, nil
	case KindAttachment:
		return p.AttachmentDays, nil
	case KindEvalSample:
		return p.EvalSampleDays, nil
	default:
		return 0, fmt.Errorf("unsupported record kind %q", kind)
	}
}

// Expiry applies a kind's retention period from creation time.
func (p Policy) Expiry(kind Kind, createdAt time.Time) (time.Time, error) {
	days, err := p.DaysFor(kind)
	if err != nil {
		return time.Time{}, err
	}
	return createdAt.Add(time.Duration(days) * 24 * time.Hour), nil
}

// PolicyPatch supports partial policy updates through the HTTP API.
type PolicyPatch struct {
	SessionDays    *int `json:"session_days"`
	PromptDays     *int `json:"prompt_days"`
	AttachmentDays *int `json:"attachment_days"`
	EvalSampleDays *int `json:"eval_sample_days"`
	BatchSize      *int `json:"batch_size"`
}

func (p Policy) Apply(patch PolicyPatch) Policy {
	if patch.SessionDays != nil {
		p.SessionDays = *patch.SessionDays
	}
	if patch.PromptDays != nil {
		p.PromptDays = *patch.PromptDays
	}
	if patch.AttachmentDays != nil {
		p.AttachmentDays = *patch.AttachmentDays
	}
	if patch.EvalSampleDays != nil {
		p.EvalSampleDays = *patch.EvalSampleDays
	}
	if patch.BatchSize != nil {
		p.BatchSize = *patch.BatchSize
	}
	return p
}

func (p Policy) MarshalJSON() ([]byte, error) {
	type alias Policy
	return json.Marshal(alias(p))
}

func isValidKind(kind Kind) bool {
	for _, candidate := range allKinds {
		if kind == candidate {
			return true
		}
	}
	return false
}
