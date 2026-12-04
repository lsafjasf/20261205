package mask

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"audit-export/internal/audit"
)

// Exported masked shapes are defined in the audit package so that
// chain summaries and persisted bundles share one concrete type.
type (
	MaskedValue     = audit.MaskedValue
	FieldOccurrence = audit.FieldOccurrence
	MaskedActor     = audit.MaskedActor
	MaskedEvent     = audit.MaskedEvent
)

// Masker applies a Policy to events. It is safe for concurrent use once
// constructed because the policy and salt are read-only.
type Masker struct {
	policy *Policy
	salt   []byte
}

// New builds a Masker for p.
func New(p *Policy) *Masker {
	if p == nil {
		p = DefaultPolicy()
	}
	return &Masker{policy: p, salt: []byte(p.EffectiveSalt())}
}

// Policy returns the active policy.
func (m *Masker) Policy() *Policy { return m.policy }

// CorrelationHash returns the deterministic "sha256:<prefix>" hash for
// a field/value pair. Including the field name in the HMAC input keeps
// correlations scoped to one sensitive field.
func (m *Masker) CorrelationHash(field, value string) string {
	mac := hmac.New(sha256.New, m.salt)
	mac.Write([]byte(strings.ToLower(field)))
	mac.Write([]byte{0})
	mac.Write([]byte(value))
	sum := hex.EncodeToString(mac.Sum(nil))
	n := m.policy.HashPrefixLen
	if n > len(sum) {
		n = len(sum)
	}
	return "sha256:" + sum[:n]
}

// DisplayValue computes the human-safe display mask for a value.
func (m *Masker) DisplayValue(field, value, strategy string) string {
	switch strategy {
	case StrategyPartialEmail:
		return maskEmail(value)
	case StrategyPartialPhone:
		return maskPhone(value)
	case StrategyPartialQuery:
		return maskQuery(value)
	case StrategyPartialIP:
		return maskIP(value)
	case StrategyHash:
		return "***"
	case StrategyRedact:
		fallthrough
	default:
		return "***"
	}
}

// MaskScalar produces the MaskedValue for one sensitive field value.
func (m *Masker) MaskScalar(field, value string) MaskedValue {
	fp, ok := m.policy.FieldPolicy(field)
	strategy := StrategyRedact
	if ok {
		strategy = fp.Strategy
	}
	return MaskedValue{
		Masked:   true,
		Field:    strings.ToLower(field),
		Strategy: strategy,
		Display:  m.DisplayValue(field, value, strategy),
		Hash:     m.CorrelationHash(field, value),
	}
}

func occurrenceFrom(mv MaskedValue) FieldOccurrence {
	return FieldOccurrence{
		Field:    mv.Field,
		Strategy: mv.Strategy,
		Display:  mv.Display,
		Hash:     mv.Hash,
	}
}

// MaskEvent returns the export-safe projection of ev plus the list of
// masked leaves found inside it.
func (m *Masker) MaskEvent(ev audit.Event) MaskedEvent {
	out := MaskedEvent{
		Seq:        ev.Seq,
		EventID:    ev.EventID,
		TraceID:    ev.TraceID,
		Kind:       ev.Kind,
		Timestamp:  ev.Timestamp,
		Status:     ev.Status,
		DurationMS: ev.DurationMS,
		Tags:       ev.Tags,
	}
	out.Actor.UserID = ev.Actor.UserID
	out.Actor.Role = ev.Actor.Role
	if ev.Actor.Email != "" {
		mv := m.MaskScalar("email", ev.Actor.Email)
		out.Actor.Email = mv
		out.MaskedFields = append(out.MaskedFields, occurrenceFrom(mv))
	}
	if ev.Actor.Phone != "" {
		mv := m.MaskScalar("phone", ev.Actor.Phone)
		out.Actor.Phone = mv
		out.MaskedFields = append(out.MaskedFields, occurrenceFrom(mv))
	}
	if len(ev.Payload) > 0 {
		out.Payload = make(map[string]any, len(ev.Payload))
		for key, val := range ev.Payload {
			out.Payload[key] = m.maskNode(key, val, &out.MaskedFields)
		}
	}
	return out
}

// MaskEvents masks a slice preserving order.
func (m *Masker) MaskEvents(events []audit.Event) []MaskedEvent {
	out := make([]MaskedEvent, 0, len(events))
	for _, ev := range events {
		out = append(out, m.MaskEvent(ev))
	}
	return out
}

func (m *Masker) maskNode(key string, val any, hits *[]FieldOccurrence) any {
	if fp, sensitive := m.policy.FieldPolicy(key); sensitive {
		if s, ok := scalarString(val); ok {
			mv := m.MaskScalar(fp.Name, s)
			*hits = append(*hits, occurrenceFrom(mv))
			return mv
		}
	}
	switch v := val.(type) {
	case map[string]any:
		next := make(map[string]any, len(v))
		for k, child := range v {
			next[k] = m.maskNode(k, child, hits)
		}
		return next
	case []any:
		next := make([]any, len(v))
		for i, child := range v {
			next[i] = m.maskNode(key, child, hits)
		}
		return next
	default:
		return val
	}
}

func scalarString(v any) (string, bool) {
	switch t := v.(type) {
	case string:
		return t, true
	case fmt.Stringer:
		return t.String(), true
	default:
		return fmt.Sprintf("%v", v), true
	}
}

// BuildReport aggregates masking statistics and correlation groups from
// masked events.
func (m *Masker) BuildReport(policyFile string, events []MaskedEvent) audit.MaskingReport {
	report := audit.MaskingReport{
		Enabled:          true,
		PolicyFile:       policyFile,
		HashAlgorithm:    m.policy.HashAlgorithm,
		SaltFingerprint:  saltFingerprint(m.salt),
		MaskedFieldNames: make([]string, 0, len(m.policy.Fields)),
	}
	fieldOrder := make([]string, 0, len(m.policy.Fields))
	for _, f := range m.policy.Fields {
		fieldOrder = append(fieldOrder, strings.ToLower(f.Name))
		report.MaskedFieldNames = append(report.MaskedFieldNames, strings.ToLower(f.Name))
	}
	stats := make(map[string]*audit.MaskedFieldStat)
	groups := make(map[string]*audit.CorrelationKey)
	for _, ev := range events {
		for _, hit := range ev.MaskedFields {
			report.MaskedOccurrences++
			st, ok := stats[hit.Field]
			if !ok {
				st = &audit.MaskedFieldStat{Field: hit.Field, Strategy: hit.Strategy}
				stats[hit.Field] = st
			}
			st.Occurrences++
			groupKey := hit.Field + "|" + hit.Hash
			g, ok := groups[groupKey]
			if !ok {
				g = &audit.CorrelationKey{Hash: hit.Hash, Field: hit.Field, Display: hit.Display}
				groups[groupKey] = g
			}
			g.Occurrences = append(g.Occurrences, audit.CorrelationRef{
				TraceID: ev.TraceID, EventID: ev.EventID, Kind: ev.Kind,
			})
		}
	}
	for _, name := range fieldOrder {
		if st, ok := stats[name]; ok {
			report.Fields = append(report.Fields, *st)
		}
	}
	for _, g := range groups {
		report.CorrelationKeys = append(report.CorrelationKeys, *g)
	}
	sort.Slice(report.CorrelationKeys, func(i, j int) bool {
		if report.CorrelationKeys[i].Field != report.CorrelationKeys[j].Field {
			return report.CorrelationKeys[i].Field < report.CorrelationKeys[j].Field
		}
		return report.CorrelationKeys[i].Hash < report.CorrelationKeys[j].Hash
	})
	return report
}

// CorrelationsForChain returns the correlation groups visible inside one
// chain's masked events.
func CorrelationsForChain(events []MaskedEvent) []audit.CorrelationKey {
	groups := make(map[string]*audit.CorrelationKey)
	for _, ev := range events {
		for _, hit := range ev.MaskedFields {
			key := hit.Field + "|" + hit.Hash
			g, ok := groups[key]
			if !ok {
				g = &audit.CorrelationKey{Hash: hit.Hash, Field: hit.Field, Display: hit.Display}
				groups[key] = g
			}
			g.Occurrences = append(g.Occurrences, audit.CorrelationRef{
				TraceID: ev.TraceID, EventID: ev.EventID, Kind: ev.Kind,
			})
		}
	}
	out := make([]audit.CorrelationKey, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hash < out[j].Hash })
	return out
}

func saltFingerprint(salt []byte) string {
	sum := sha256.Sum256(salt)
	return "sha256:" + hex.EncodeToString(sum[:])[:12]
}

func maskEmail(v string) string {
	at := strings.IndexByte(v, '@')
	if at <= 0 {
		return "***"
	}
	local := v[:at]
	domain := v[at:]
	if len(local) == 1 {
		return local + "***" + domain
	}
	return local[:1] + "***" + domain
}

func maskPhone(v string) string {
	digits := strings.NewReplacer(" ", "", "-", "", "+", "").Replace(v)
	if len(digits) < 7 {
		return "***"
	}
	head := digits[:3]
	tail := digits[len(digits)-4:]
	return head + "****" + tail
}

func maskQuery(v string) string {
	runes := []rune(strings.TrimSpace(v))
	if len(runes) == 0 {
		return "***"
	}
	if len(runes) <= 2 {
		return string(runes[0]) + "**"
	}
	return string(runes[:2]) + strings.Repeat("*", len(runes)-2)
}

func maskIP(v string) string {
	parts := strings.Split(v, ".")
	if len(parts) != 4 {
		return "***"
	}
	return parts[0] + "." + parts[1] + ".*.*"
}

func minLen(a, b int) int {
	if a < b {
		return a
	}
	return b
}
