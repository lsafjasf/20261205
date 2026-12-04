package retention

import "fmt"

type ResolvedRule struct {
	PolicyRevision  int
	Retention       Span
	RetentionSource string
	Recovery        Span
	RecoverySource  string
}

// Resolve applies field-level inheritance. The order is intentionally
// user > tenant > feature > defaults: an individual user's explicit choice
// is the most specific control, while feature defaults apply across tenants.
func Resolve(p Policy, artifact Artifact) (ResolvedRule, error) {
	if err := p.Validate(); err != nil {
		return ResolvedRule{}, fmt.Errorf("invalid policy: %w", err)
	}
	retention, retentionSource := resolveSpan(p, artifact, func(r Rules) *Span {
		return r.ForKind(artifact.Kind)
	})
	recovery, recoverySource := resolveSpan(p, artifact, func(r Rules) *Span {
		return r.Recovery
	})
	if retention == nil {
		return ResolvedRule{}, fmt.Errorf("no retention rule for artifact %q", artifact.ID)
	}
	if recovery == nil {
		return ResolvedRule{}, fmt.Errorf("no recovery rule for artifact %q", artifact.ID)
	}
	return ResolvedRule{
		PolicyRevision:  p.Revision,
		Retention:       *retention,
		RetentionSource: retentionSource,
		Recovery:        *recovery,
		RecoverySource:  recoverySource,
	}, nil
}

func resolveSpan(p Policy, artifact Artifact, getter func(Rules) *Span) (*Span, string) {
	if rules, ok := p.Users[artifact.UserID]; ok {
		if value := getter(rules); value != nil {
			return value, "user:" + artifact.UserID
		}
	}
	if rules, ok := p.Tenants[artifact.TenantID]; ok {
		if value := getter(rules); value != nil {
			return value, "tenant:" + artifact.TenantID
		}
	}
	if rules, ok := p.Features[artifact.FeatureID]; ok {
		if value := getter(rules); value != nil {
			return value, "feature:" + artifact.FeatureID
		}
	}
	return getter(p.Defaults), "default"
}
