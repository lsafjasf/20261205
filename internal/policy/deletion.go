package policy

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// DeletionConfig is the deletion_policy.json shape: an explicit
// allowlist of field paths that a deletion request may remove.
type DeletionConfig struct {
	PolicyVersion   string   `json:"policy_version"`
	Description     string   `json:"description"`
	TombstoneMarker string   `json:"tombstone_marker"`
	AllowedFields   []string `json:"allowed_fields"`
	ProtectedFields []string `json:"protected_fields"`
}

// DefaultDeletionConfig mirrors configs/deletion_policy.json.
func DefaultDeletionConfig() *DeletionConfig {
	return &DeletionConfig{
		PolicyVersion:   "1.0",
		TombstoneMarker: "[deleted]",
		AllowedFields: []string{
			"payload.prompt", "payload.user_input", "payload.query",
			"payload.client_ip", "actor.email", "actor.phone",
		},
		ProtectedFields: []string{
			"seq", "event_id", "trace_id", "kind", "ts", "status",
			"actor.user_id", "actor.role",
			"payload.api_key", "payload.token", "payload.secret",
		},
	}
}

// LoadDeletionConfig reads a deletion policy JSON file.
func LoadDeletionConfig(path string) (*DeletionConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read deletion policy %s: %w", path, err)
	}
	cfg := DefaultDeletionConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse deletion policy %s: %w", path, err)
	}
	if len(cfg.AllowedFields) == 0 {
		cfg = DefaultDeletionConfig()
	}
	if cfg.TombstoneMarker == "" {
		cfg.TombstoneMarker = "[deleted]"
	}
	return cfg, nil
}

// Allowed reports whether path is on the deletion allowlist.
func (c *DeletionConfig) Allowed(path string) bool {
	for _, allowed := range c.AllowedFields {
		if allowed == path {
			return true
		}
	}
	return false
}

// ValidateFields partitions requested paths into allowed and rejected.
// A deletion request must be rejected wholesale if any field is not
// allowlisted, so callers should only apply the request when
// len(rejected) == 0.
func (c *DeletionConfig) ValidateFields(fields []string) (allowed []string, rejected []string) {
	seen := make(map[string]bool)
	for _, field := range fields {
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		if c.Allowed(field) {
			allowed = append(allowed, field)
		} else {
			rejected = append(rejected, field)
		}
	}
	sort.Strings(allowed)
	sort.Strings(rejected)
	return allowed, rejected
}
