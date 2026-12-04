package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"toolpolicy/internal/model"
)

const validatorIdentity = "os.Root+sha256+protected-value-scan/v1"

type fingerprintPayload struct {
	Validator       string                `json:"validator"`
	SampleVersion   string                `json:"sample_version"`
	ResponseVersion string                `json:"response_version"`
	Case            model.CaseSample      `json:"case"`
	Response        model.ResponseFixture `json:"response"`
	RuleVersions    map[string]string     `json:"rule_versions"`
}

// Fingerprint binds a case to its request sample, replayed response fixture,
// and the versions of the rules it exercises. Matching fingerprints are safe
// to reuse without replaying the tool again.
func Fingerprint(sample model.CaseSample, fixture model.ResponseFixture, rules model.RuleSet, sampleVersion, responseVersion string) string {
	versions := make(map[string]string, len(sample.Rules))
	for _, rule := range sample.Rules {
		versions[rule] = rules.Rules[rule]
	}
	payload := fingerprintPayload{
		Validator:       validatorIdentity,
		SampleVersion:   sampleVersion,
		ResponseVersion: responseVersion,
		Case:            sample,
		Response:        fixture,
		RuleVersions:    versions,
	}
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ChangedRules lists version changes between a previous evaluation and the
// current rule set.
func ChangedRules(previous map[string]string, current model.RuleSet) []string {
	if len(previous) == 0 {
		return nil
	}
	changed := make([]string, 0)
	for rule, version := range current.Rules {
		if previous[rule] != version {
			changed = append(changed, rule)
		}
	}
	for rule := range previous {
		if _, ok := current.Rules[rule]; !ok {
			changed = append(changed, rule)
		}
	}
	sort.Strings(changed)
	return changed
}

// AffectedCases returns the cases bound to any changed rule.
func AffectedCases(samples []model.CaseSample, changed []string) []string {
	if len(changed) == 0 {
		return nil
	}
	changedSet := make(map[string]bool, len(changed))
	for _, rule := range changed {
		changedSet[rule] = true
	}
	affected := make([]string, 0)
	for _, sample := range samples {
		for _, rule := range sample.Rules {
			if changedSet[rule] {
				affected = append(affected, sample.CaseID)
				break
			}
		}
	}
	return affected
}
