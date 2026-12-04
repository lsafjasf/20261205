package service

import (
	"fmt"

	"consentflow/internal/catalog"
)

// DeniedError explains why a request was blocked. Tutorial completion
// is deliberately not a way to clear this error: only a real grant is.
type DeniedError struct {
	TargetID     string
	Reason       string
	TutorialDone bool
}

func (e *DeniedError) Error() string {
	if e.TutorialDone {
		return fmt.Sprintf("service: target %q is not authorized: %s (tutorial completed, but reading it is not consent)",
			e.TargetID, e.Reason)
	}
	return fmt.Sprintf("service: target %q is not authorized: %s", e.TargetID, e.Reason)
}

// ValidationError covers unknown features or targets.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return "service: " + e.Message
}

func unknownTarget(targetID string) error {
	return &ValidationError{Message: fmt.Sprintf("unknown permission target %q", targetID)}
}

func unknownFeature(featureID string) error {
	return &ValidationError{Message: fmt.Sprintf("unknown feature %q", featureID)}
}

// TargetStatus is the combined explanation-page view for one target.
type TargetStatus struct {
	catalog.Target
	Granted       bool   `json:"granted"`
	Decided       bool   `json:"decided"`
	TutorialDone  bool   `json:"tutorialDone"`
	EffectiveHint string `json:"effectiveHint"`
}
