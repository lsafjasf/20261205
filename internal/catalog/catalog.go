package catalog

import (
	"fmt"
	"iter"
	"maps"
	"slices"
)

// Kind identifies what a permission target grants access to.
type Kind string

const (
	// KindData is readable user or local data.
	KindData Kind = "data"
	// KindModel is a model capability invoked on local mocks.
	KindModel Kind = "model"
	// KindAction is an action that cannot be automatically undone.
	KindAction Kind = "action"
)

// Target is a single, independently grantable permission object.
type Target struct {
	ID          string `json:"id"`
	Kind        Kind   `json:"kind"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Irreversible is meaningful for KindAction and surfaces the
	// "cannot be undone" warning on the explanation page.
	Irreversible bool `json:"irreversible,omitempty"`
}

// Feature groups the permission targets shown during first entry.
type Feature struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Summary   string   `json:"summary"`
	TargetIDs []string `json:"targetIds"`

	targetIndex map[string]Target
}

// Catalog is the in-memory registry of features and their targets.
type Catalog struct {
	features map[string]*Feature
	targets  map[string]Target
	owner    map[string]string
}

// New builds a catalog, validating that every feature references
// known targets and that no identifiers collide.
func New(features []Feature, targets []Target) (*Catalog, error) {
	c := &Catalog{
		features: make(map[string]*Feature, len(features)),
		targets:  make(map[string]Target, len(targets)),
		owner:    make(map[string]string),
	}
	for _, target := range targets {
		if target.ID == "" {
			return nil, fmt.Errorf("catalog: target with empty id")
		}
		if _, exists := c.targets[target.ID]; exists {
			return nil, fmt.Errorf("catalog: duplicate target id %q", target.ID)
		}
		if !validKind(target.Kind) {
			return nil, fmt.Errorf("catalog: target %q has unknown kind %q", target.ID, target.Kind)
		}
		if target.Kind == KindAction && !target.Irreversible {
			return nil, fmt.Errorf("catalog: action target %q must be marked irreversible", target.ID)
		}
		c.targets[target.ID] = target
	}
	for _, feature := range features {
		if feature.ID == "" {
			return nil, fmt.Errorf("catalog: feature with empty id")
		}
		if _, exists := c.features[feature.ID]; exists {
			return nil, fmt.Errorf("catalog: duplicate feature id %q", feature.ID)
		}
		index := make(map[string]Target, len(feature.TargetIDs))
		for _, id := range feature.TargetIDs {
			target, ok := c.targets[id]
			if !ok {
				return nil, fmt.Errorf("catalog: feature %q references unknown target %q", feature.ID, id)
			}
			if _, dup := index[id]; dup {
				return nil, fmt.Errorf("catalog: feature %q lists target %q more than once", feature.ID, id)
			}
			index[id] = target
			c.owner[id] = feature.ID
		}
		copied := feature
		copied.targetIndex = index
		c.features[feature.ID] = &copied
	}
	return c, nil
}

// FeatureOfTarget reports which feature owns a target id.
func (c *Catalog) FeatureOfTarget(targetID string) (string, bool) {
	id, ok := c.owner[targetID]
	return id, ok
}

func validKind(kind Kind) bool {
	return kind == KindData || kind == KindModel || kind == KindAction
}

// Feature returns a registered feature.
func (c *Catalog) Feature(id string) (Feature, bool) {
	feature, ok := c.features[id]
	if !ok {
		return Feature{}, false
	}
	return *feature, true
}

// Target returns a registered permission target.
func (c *Catalog) Target(id string) (Target, bool) {
	target, ok := c.targets[id]
	return target, ok
}

// Features iterates over registered features in registration order.
func (c *Catalog) Features() iter.Seq[Feature] {
	ids := slices.Sorted(maps.Keys(c.features))
	return func(yield func(Feature) bool) {
		for _, id := range ids {
			if !yield(*c.features[id]) {
				return
			}
		}
	}
}

// Targets returns the permission targets belonging to a feature.
func (c *Catalog) Targets(featureID string) ([]Target, error) {
	feature, ok := c.features[featureID]
	if !ok {
		return nil, fmt.Errorf("catalog: unknown feature %q", featureID)
	}
	targets := make([]Target, 0, len(feature.TargetIDs))
	for _, id := range feature.TargetIDs {
		targets = append(targets, feature.targetIndex[id])
	}
	return targets, nil
}
