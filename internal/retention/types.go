package retention

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const SchemaVersion = 1

type Kind string

const (
	KindPrompt     Kind = "prompt"
	KindAttachment Kind = "attachment"
	KindSummary    Kind = "summary"
)

var Kinds = []Kind{KindPrompt, KindAttachment, KindSummary}

func (k Kind) Valid() bool {
	return k == KindPrompt || k == KindAttachment || k == KindSummary
}

// Span is a duration encoded as a human-readable Go duration string.
// A zero value is valid and means "delete immediately" when used explicitly.
type Span time.Duration

func SpanOf(d time.Duration) *Span {
	s := Span(d)
	return &s
}

func (s Span) Duration() time.Duration {
	return time.Duration(s)
}

func (s Span) Seconds() int64 {
	return int64(time.Duration(s) / time.Second)
}

func (s Span) String() string {
	return time.Duration(s).String()
}

func (s Span) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

func (s *Span) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return fmt.Errorf("duration must be a string such as \"24h\": %w", err)
	}
	d, err := time.ParseDuration(text)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", text, err)
	}
	*s = Span(d)
	return nil
}

func (s Span) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

func (s *Span) UnmarshalText(text []byte) error {
	d, err := time.ParseDuration(string(text))
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", string(text), err)
	}
	*s = Span(d)
	return nil
}

// Rules contains partial retention overrides for one policy scope.
// Nil fields inherit from the next broader scope.
type Rules struct {
	Prompt     *Span `json:"prompt,omitempty"`
	Attachment *Span `json:"attachment,omitempty"`
	Summary    *Span `json:"summary,omitempty"`
	Recovery   *Span `json:"recovery,omitempty"`
}

func (r Rules) ForKind(kind Kind) *Span {
	switch kind {
	case KindPrompt:
		return r.Prompt
	case KindAttachment:
		return r.Attachment
	case KindSummary:
		return r.Summary
	default:
		return nil
	}
}

func (r Rules) Validate() error {
	for _, check := range []struct {
		name string
		span *Span
	}{
		{name: "prompt", span: r.Prompt},
		{name: "attachment", span: r.Attachment},
		{name: "summary", span: r.Summary},
		{name: "recovery", span: r.Recovery},
	} {
		if check.span != nil && check.span.Duration() < 0 {
			return fmt.Errorf("%s retention cannot be negative", check.name)
		}
	}
	return nil
}

// Policy uses field-level precedence: user > tenant > feature > defaults.
// Each map contains only overrides; omitted fields inherit.
type Policy struct {
	Revision  int              `json:"revision"`
	UpdatedAt time.Time        `json:"updated_at"`
	Reason    string           `json:"reason,omitempty"`
	Defaults  Rules            `json:"defaults"`
	Features  map[string]Rules `json:"features,omitempty"`
	Tenants   map[string]Rules `json:"tenants,omitempty"`
	Users     map[string]Rules `json:"users,omitempty"`
}

func (p Policy) Clone() Policy {
	clone := p
	clone.Features = cloneRulesMap(p.Features)
	clone.Tenants = cloneRulesMap(p.Tenants)
	clone.Users = cloneRulesMap(p.Users)
	return clone
}

func cloneRulesMap(in map[string]Rules) map[string]Rules {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]Rules, len(in))
	for key, rules := range in {
		out[key] = rules
	}
	return out
}

func (p Policy) Validate() error {
	if p.Revision <= 0 {
		return fmt.Errorf("policy revision must be positive")
	}
	if p.UpdatedAt.IsZero() {
		return fmt.Errorf("policy updated_at is required")
	}
	if err := p.Defaults.Validate(); err != nil {
		return fmt.Errorf("defaults: %w", err)
	}
	for _, required := range []struct {
		name  string
		value *Span
	}{
		{name: "prompt", value: p.Defaults.Prompt},
		{name: "attachment", value: p.Defaults.Attachment},
		{name: "summary", value: p.Defaults.Summary},
		{name: "recovery", value: p.Defaults.Recovery},
	} {
		if required.value == nil {
			return fmt.Errorf("defaults.%s is required", required.name)
		}
	}
	for _, name := range SortedKeys(p.Features) {
		rules := p.Features[name]
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("feature scope id cannot be empty")
		}
		if err := rules.Validate(); err != nil {
			return fmt.Errorf("feature %q: %w", name, err)
		}
	}
	for _, name := range SortedKeys(p.Tenants) {
		rules := p.Tenants[name]
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("tenant scope id cannot be empty")
		}
		if err := rules.Validate(); err != nil {
			return fmt.Errorf("tenant %q: %w", name, err)
		}
	}
	for _, name := range SortedKeys(p.Users) {
		rules := p.Users[name]
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("user scope id cannot be empty")
		}
		if err := rules.Validate(); err != nil {
			return fmt.Errorf("user %q: %w", name, err)
		}
	}
	return nil
}

type Artifact struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	UserID    string    `json:"user_id"`
	FeatureID string    `json:"feature_id"`
	Kind      Kind      `json:"kind"`
	CreatedAt time.Time `json:"created_at"`
	SizeBytes int64     `json:"size_bytes"`
	Label     string    `json:"label"`
}

func (a Artifact) Validate() error {
	if strings.TrimSpace(a.ID) == "" {
		return fmt.Errorf("artifact id is required")
	}
	if a.TenantID == "" || a.UserID == "" || a.FeatureID == "" {
		return fmt.Errorf("artifact %q must have tenant, user and feature ids", a.ID)
	}
	if !a.Kind.Valid() {
		return fmt.Errorf("artifact %q has invalid kind %q", a.ID, a.Kind)
	}
	if a.CreatedAt.IsZero() {
		return fmt.Errorf("artifact %q has no created_at", a.ID)
	}
	if a.SizeBytes < 0 {
		return fmt.Errorf("artifact %q has negative size", a.ID)
	}
	return nil
}

type PurgeRecord struct {
	ArtifactID     string    `json:"artifact_id"`
	TenantID       string    `json:"tenant_id"`
	UserID         string    `json:"user_id"`
	FeatureID      string    `json:"feature_id"`
	Kind           Kind      `json:"kind"`
	PurgedAt       time.Time `json:"purged_at"`
	PolicyRevision int       `json:"policy_revision"`
	Reason         string    `json:"reason"`
}

type State struct {
	SchemaVersion int           `json:"schema_version"`
	SeededAt      time.Time     `json:"seeded_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
	Policy        Policy        `json:"policy"`
	PolicyHistory []Policy      `json:"policy_history,omitempty"`
	Artifacts     []Artifact    `json:"artifacts"`
	PurgeLedger   []PurgeRecord `json:"purge_ledger,omitempty"`
}

func (s *State) Validate() error {
	if s.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema version %d", s.SchemaVersion)
	}
	if s.SeededAt.IsZero() || s.UpdatedAt.IsZero() {
		return fmt.Errorf("state seeded_at and updated_at are required")
	}
	if err := s.Policy.Validate(); err != nil {
		return fmt.Errorf("current policy: %w", err)
	}
	historyRevisions := make(map[int]struct{}, len(s.PolicyHistory))
	for i, policy := range s.PolicyHistory {
		if err := policy.Validate(); err != nil {
			return fmt.Errorf("policy history %d: %w", i, err)
		}
		if policy.Revision == s.Policy.Revision {
			return fmt.Errorf("policy history %d duplicates current revision %d", i, policy.Revision)
		}
		if policy.Revision > s.Policy.Revision {
			return fmt.Errorf("policy history %d revision %d is newer than current revision %d", i, policy.Revision, s.Policy.Revision)
		}
		if _, exists := historyRevisions[policy.Revision]; exists {
			return fmt.Errorf("policy history contains duplicate revision %d", policy.Revision)
		}
		historyRevisions[policy.Revision] = struct{}{}
	}
	ids := make(map[string]struct{}, len(s.Artifacts))
	artifactsByID := make(map[string]Artifact, len(s.Artifacts))
	for i, artifact := range s.Artifacts {
		if err := artifact.Validate(); err != nil {
			return fmt.Errorf("artifact %d: %w", i, err)
		}
		if _, exists := ids[artifact.ID]; exists {
			return fmt.Errorf("duplicate artifact id %q", artifact.ID)
		}
		ids[artifact.ID] = struct{}{}
		artifactsByID[artifact.ID] = artifact
	}
	ledger := make(map[string]struct{}, len(s.PurgeLedger))
	for i, record := range s.PurgeLedger {
		artifact, exists := artifactsByID[record.ArtifactID]
		if !exists {
			return fmt.Errorf("purge ledger %d references unknown artifact %q", i, record.ArtifactID)
		}
		if _, exists := ledger[record.ArtifactID]; exists {
			return fmt.Errorf("duplicate purge record for %q", record.ArtifactID)
		}
		if record.PurgedAt.IsZero() {
			return fmt.Errorf("purge record for %q has no purged_at", record.ArtifactID)
		}
		if record.PolicyRevision <= 0 {
			return fmt.Errorf("purge record for %q has invalid policy revision", record.ArtifactID)
		}
		if record.TenantID != artifact.TenantID || record.UserID != artifact.UserID ||
			record.FeatureID != artifact.FeatureID || record.Kind != artifact.Kind {
			return fmt.Errorf("purge record for %q does not match artifact metadata", record.ArtifactID)
		}
		ledger[record.ArtifactID] = struct{}{}
	}
	return nil
}

func (s *State) Ledger() map[string]PurgeRecord {
	ledger := make(map[string]PurgeRecord, len(s.PurgeLedger))
	for _, record := range s.PurgeLedger {
		ledger[record.ArtifactID] = record
	}
	return ledger
}

func (s *State) LookupRevision(revision int) (Policy, bool) {
	if s.Policy.Revision == revision {
		return s.Policy, true
	}
	for _, historical := range s.PolicyHistory {
		if historical.Revision == revision {
			return historical, true
		}
	}
	return Policy{}, false
}

type Filter struct {
	TenantID  string `json:"tenant_id,omitempty"`
	UserID    string `json:"user_id,omitempty"`
	FeatureID string `json:"feature_id,omitempty"`
	Kind      Kind   `json:"kind,omitempty"`
}

func (f Filter) Match(a Artifact) bool {
	if f.TenantID != "" && a.TenantID != f.TenantID {
		return false
	}
	if f.UserID != "" && a.UserID != f.UserID {
		return false
	}
	if f.FeatureID != "" && a.FeatureID != f.FeatureID {
		return false
	}
	if f.Kind != "" && a.Kind != f.Kind {
		return false
	}
	return true
}

func SortedKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// DecodeJSON rejects trailing content, which catches malformed policy files.
func DecodeJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != nil {
		if err != io.EOF {
			return fmt.Errorf("unexpected trailing JSON content: %w", err)
		}
		return nil
	}
	return fmt.Errorf("unexpected trailing JSON content")
}
