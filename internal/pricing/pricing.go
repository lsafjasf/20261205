package pricing

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/timeline"
)

var ErrNoPriceVersion = errors.New("no price version effective at timestamp")
var ErrNoModelPrice = errors.New("model price missing in effective price version")
var ErrNoToolPrice = errors.New("tool price missing in effective price version")

type Catalog struct {
	Data domain.PriceCatalog
}

func New(c domain.PriceCatalog) (*Catalog, error) {
	if err := domain.ValidatePriceCatalog(c); err != nil {
		return nil, err
	}
	return &Catalog{Data: c}, nil
}

func (c *Catalog) VersionAt(ts time.Time) (*domain.PriceVersion, error) {
	ts = ts.UTC()
	for i := range c.Data.Versions {
		v := &c.Data.Versions[i]
		end := timeline.EndOr(v.EffectiveTo)
		if !ts.Before(v.EffectiveFrom.UTC()) && ts.Before(end) {
			return v, nil
		}
	}
	return nil, ErrNoPriceVersion
}

func (c *Catalog) Model(model string, ts time.Time) (domain.ModelPrice, *domain.PriceVersion, error) {
	v, err := c.VersionAt(ts)
	if err != nil {
		return domain.ModelPrice{}, nil, fmt.Errorf("%w for %s", err, model)
	}
	price, ok := v.Models[model]
	if !ok {
		return domain.ModelPrice{}, v, fmt.Errorf("%w: %s in %s", ErrNoModelPrice, model, v.ID)
	}
	return price, v, nil
}

func (c *Catalog) Tool(tool string, ts time.Time) (domain.ToolPrice, *domain.PriceVersion, error) {
	v, err := c.VersionAt(ts)
	if err != nil {
		return domain.ToolPrice{}, nil, fmt.Errorf("%w for tool %s", err, tool)
	}
	price, ok := v.Tools[tool]
	if !ok {
		return domain.ToolPrice{}, v, fmt.Errorf("%w: %s in %s", ErrNoToolPrice, tool, v.ID)
	}
	return price, v, nil
}

type priceSignature struct {
	Models map[string]domain.ModelPrice `json:"models"`
	Tools  map[string]domain.ToolPrice  `json:"tools"`
}

func (c *Catalog) Signature(ts time.Time) string {
	v, err := c.VersionAt(ts)
	if err != nil {
		return ""
	}
	sig := priceSignature{Models: v.Models, Tools: v.Tools}
	b, err := json.Marshal(sig)
	if err != nil {
		return ""
	}
	return string(b)
}

func Affected(oldCatalog, newCatalog *Catalog) []period.Interval {
	if oldCatalog == nil {
		return []period.Interval{{From: timeline.MinTime, To: timeline.MaxTime}}
	}
	var points []time.Time
	for _, c := range []*Catalog{oldCatalog, newCatalog} {
		if c == nil {
			continue
		}
		for _, v := range c.Data.Versions {
			points = append(points, v.EffectiveFrom, timeline.EndOr(v.EffectiveTo))
		}
	}
	oldSig := func(t time.Time) string {
		if oldCatalog == nil {
			return ""
		}
		return oldCatalog.Signature(t)
	}
	newSig := func(t time.Time) string {
		if newCatalog == nil {
			return ""
		}
		return newCatalog.Signature(t)
	}
	return timeline.Compare(oldSig, newSig, points)
}

func VersionIDsBetween(c *Catalog, from, to time.Time) []string {
	if c == nil {
		return nil
	}
	var ids []string
	for _, v := range c.Data.Versions {
		if !timeline.EndOr(v.EffectiveTo).After(from) || !v.EffectiveFrom.Before(to) {
			continue
		}
		ids = append(ids, v.ID)
	}
	return ids
}
