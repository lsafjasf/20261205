// Package mask implements sensitive-field masking for audit exports.
// Raw values are replaced by a display mask while a deterministic
// HMAC-SHA256 correlation hash is retained, so the same sensitive value
// can still be linked across events and call chains after masking.
package mask

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Strategy names supported by the masker.
const (
	StrategyRedact       = "redact"
	StrategyPartialEmail = "partial_email"
	StrategyPartialPhone = "partial_phone"
	StrategyPartialQuery = "partial_query"
	StrategyPartialIP    = "partial_ip"
	StrategyHash         = "hash"
)

// FieldPolicy configures masking for one sensitive field name.
type FieldPolicy struct {
	Name      string `json:"name"`
	Strategy  string `json:"strategy"`
	Correlate bool   `json:"correlate"`
}

// Policy is the masking policy loaded from configs/masking_policy.json.
type Policy struct {
	PolicyVersion string        `json:"policy_version"`
	Description   string        `json:"description"`
	SaltEnv       string        `json:"salt_env"`
	Salt          string        `json:"salt"`
	HashAlgorithm string        `json:"hash_algorithm"`
	HashPrefixLen int           `json:"hash_prefix_len"`
	Fields        []FieldPolicy `json:"fields"`
	PolicyFile    string        `json:"-"`
}

// DefaultPolicy returns the built-in policy that mirrors
// configs/masking_policy.json. It is used when no config file is found
// (tests, embedded runs) so behaviour never depends on the working dir.
func DefaultPolicy() *Policy {
	return &Policy{
		PolicyVersion: "1.0",
		SaltEnv:       "AUDIT_MASK_SALT",
		Salt:          "uid4-0018-local-demo-salt",
		HashAlgorithm: "hmac-sha256",
		HashPrefixLen: 16,
		Fields: []FieldPolicy{
			{Name: "api_key", Strategy: StrategyRedact, Correlate: true},
			{Name: "token", Strategy: StrategyRedact, Correlate: true},
			{Name: "secret", Strategy: StrategyRedact, Correlate: true},
			{Name: "password", Strategy: StrategyRedact, Correlate: true},
			{Name: "email", Strategy: StrategyPartialEmail, Correlate: true},
			{Name: "phone", Strategy: StrategyPartialPhone, Correlate: true},
			{Name: "prompt", Strategy: StrategyRedact, Correlate: true},
			{Name: "user_input", Strategy: StrategyRedact, Correlate: true},
			{Name: "query", Strategy: StrategyPartialQuery, Correlate: true},
			{Name: "client_ip", Strategy: StrategyPartialIP, Correlate: true},
		},
	}
}

// LoadPolicyFile reads a masking policy JSON file.
func LoadPolicyFile(path string) (*Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read masking policy %s: %w", path, err)
	}
	p := DefaultPolicy()
	if err := json.Unmarshal(data, p); err != nil {
		return nil, fmt.Errorf("parse masking policy %s: %w", path, err)
	}
	p.PolicyFile = path
	if p.HashPrefixLen <= 0 || p.HashPrefixLen > 64 {
		p.HashPrefixLen = 16
	}
	if p.HashAlgorithm == "" {
		p.HashAlgorithm = "hmac-sha256"
	}
	return p, nil
}

// EffectiveSalt returns the deployment salt: the environment variable
// named by SaltEnv wins over the in-file demo salt.
func (p *Policy) EffectiveSalt() string {
	if p.SaltEnv != "" {
		if v := strings.TrimSpace(os.Getenv(p.SaltEnv)); v != "" {
			return v
		}
	}
	return p.Salt
}

// FieldPolicy looks up the policy for a case-insensitive field name.
func (p *Policy) FieldPolicy(name string) (FieldPolicy, bool) {
	lower := strings.ToLower(name)
	for _, f := range p.Fields {
		if strings.ToLower(f.Name) == lower {
			return f, true
		}
	}
	return FieldPolicy{}, false
}
