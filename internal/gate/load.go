package gate

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// LoadPolicy reads and validates the per-category sample sizes and thresholds.
func LoadPolicy(path string) (PolicyConfig, error) {
	var policy PolicyConfig
	if err := readStrictJSON(path, &policy); err != nil {
		return PolicyConfig{}, err
	}
	if len(policy.Categories) == 0 {
		return PolicyConfig{}, fmt.Errorf("policy %q defines no categories", path)
	}
	for category, item := range policy.Categories {
		if item.MinSamples <= 0 {
			return PolicyConfig{}, fmt.Errorf("policy category %q requires a positive min_samples", category)
		}
		if item.MaxFailureRate < 0 || item.MaxFailureRate > 1 {
			return PolicyConfig{}, fmt.Errorf("policy category %q max_failure_rate must be within [0,1]", category)
		}
	}
	return policy, nil
}

// LoadExemptions reads exemption records bound to an owner and expiry window.
func LoadExemptions(path string) (ExemptionConfig, error) {
	var config ExemptionConfig
	if err := readStrictJSON(path, &config); err != nil {
		return ExemptionConfig{}, err
	}
	seen := map[string]bool{}
	for _, exemption := range config.Exemptions {
		if exemption.ID == "" {
			return ExemptionConfig{}, fmt.Errorf("exemption is missing id")
		}
		if seen[exemption.ID] {
			return ExemptionConfig{}, fmt.Errorf("duplicate exemption id %q", exemption.ID)
		}
		seen[exemption.ID] = true
		if exemption.Category == "" {
			return ExemptionConfig{}, fmt.Errorf("exemption %q is missing category", exemption.ID)
		}
		if exemption.Owner == "" {
			return ExemptionConfig{}, fmt.Errorf("exemption %q is missing owner", exemption.ID)
		}
		if exemption.ExpiresAt.IsZero() {
			return ExemptionConfig{}, fmt.Errorf("exemption %q is missing expires_at", exemption.ID)
		}
	}
	return config, nil
}

// LoadSamples reads local mock evaluation samples.
func LoadSamples(path string) (SampleFile, error) {
	var samples SampleFile
	if err := readStrictJSON(path, &samples); err != nil {
		return SampleFile{}, err
	}
	if len(samples.Samples) == 0 {
		return SampleFile{}, fmt.Errorf("sample file %q contains no samples", path)
	}
	for _, sample := range samples.Samples {
		if sample.ID == "" {
			return SampleFile{}, fmt.Errorf("sample is missing id")
		}
		if sample.Category == "" {
			return SampleFile{}, fmt.Errorf("sample %q is missing category", sample.ID)
		}
	}
	return samples, nil
}

func readStrictJSON(path string, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("decode %s: expected a single JSON document", path)
	}
	return nil
}
