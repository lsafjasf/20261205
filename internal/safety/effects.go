package safety

import (
	"crypto/sha256"
	"encoding/hex"

	"toolpolicy/internal/model"
)

// EffectCount returns the total side effects produced across replayed
// attempts.
func EffectCount(attempts []model.Attempt) int {
	total := 0
	for _, attempt := range attempts {
		total += len(attempt.Effects)
	}
	return total
}

// DuplicateEffects hashes each semantic effect identity with SHA-256 and
// returns the keys that were produced more than once. This is a standard
// library idempotency check and does not depend on process-global state.
func DuplicateEffects(attempts []model.Attempt) []string {
	seen := make(map[string]bool)
	duplicates := make([]string, 0)
	reported := make(map[string]bool)
	for _, attempt := range attempts {
		for _, effect := range attempt.Effects {
			sum := sha256.Sum256([]byte(effect.Kind + "\x00" + effect.Key))
			id := hex.EncodeToString(sum[:])
			if seen[id] && !reported[effect.Key] {
				duplicates = append(duplicates, effect.Key)
				reported[effect.Key] = true
			}
			seen[id] = true
		}
	}
	return duplicates
}
