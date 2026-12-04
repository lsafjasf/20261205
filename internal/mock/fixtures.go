package mock

import "hallucination-eval/internal/domain"

// Samples returns the fixed fixture set used for offline evaluation. The set
// contains two samples per error scenario so every category clears the
// minimum-sample threshold.
func Samples() []domain.Sample {
	samples := make([]domain.Sample, 0, 8)
	samples = append(samples, factAndCitationSamples()...)
	samples = append(samples, calcSamples()...)
	samples = append(samples, coverageSamples()...)
	return samples
}
