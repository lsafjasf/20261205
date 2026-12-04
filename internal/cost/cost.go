package cost

import (
	"fmt"
	"math"
	"time"

	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/pricing"
	"costattribution/internal/rules"
)

type Component struct {
	Amount float64
	Known  bool
	Reason string
}

type EventCost struct {
	EventID          string
	Timestamp        time.Time
	Period           string
	Feature          string
	Team             string
	Customer         string
	Model            string
	Tool             string
	Call             Component
	Retry            Component
	Cache            Component
	ToolCost         Component
	Total            Component
	Currency         string
	MissingReasons   []string
	Retried          bool
	CacheReadTokens  int64
	CacheWriteTokens int64
	ToolCalls        int64
	Rule             *domain.Rule
	PriceVersionID   string
}

type Engine struct {
	Prices *pricing.Catalog
	Rules  *rules.Resolver
}

func New(prices *pricing.Catalog, ruleResolver *rules.Resolver) (*Engine, error) {
	if prices == nil {
		return nil, fmt.Errorf("price catalog is required")
	}
	if ruleResolver == nil {
		return nil, fmt.Errorf("rule resolver is required")
	}
	return &Engine{Prices: prices, Rules: ruleResolver}, nil
}

func (e *Engine) Cost(event domain.Event, asOf time.Time) EventCost {
	attr, rule := e.Rules.Apply(event, asOf)
	result := EventCost{
		EventID:   event.ID,
		Timestamp: event.Timestamp.UTC(),
		Period:    period.Of(event.Timestamp).Key,
		Feature:   attr.Feature,
		Team:      attr.Team,
		Customer:  attr.Customer,
		Model:     event.Model,
		Tool:      event.Tool,
		Retried:   event.Retried(),
		Rule:      rule,
	}
	switch event.Kind {
	case domain.KindModelCall:
		e.modelCall(event, &result)
	case domain.KindToolCall:
		e.toolCall(event, &result)
	default:
		result.Call = Component{Reason: "unsupported event kind"}
	}
	result.Total = total(result.Call, result.Retry, result.Cache, result.ToolCost)
	result.MissingReasons = collectReasons(result)
	if event.Usage != nil {
		result.CacheReadTokens = event.Usage.CacheReadTokens
		result.CacheWriteTokens = event.Usage.CacheWriteTokens
	}
	if event.ToolCalls != nil {
		result.ToolCalls = *event.ToolCalls
	}
	return result
}

func (e *Engine) modelCall(event domain.Event, result *EventCost) {
	result.ToolCost = Component{Amount: 0, Known: true}
	if event.Usage == nil {
		result.Call = Component{Reason: "token usage missing"}
		result.Retry = Component{Reason: "token usage missing"}
		result.Cache = Component{Reason: "token usage missing"}
		return
	}
	price, version, err := e.Prices.Model(event.Model, event.Timestamp)
	if err != nil {
		result.Call = Component{Reason: err.Error()}
		result.Retry = Component{Reason: err.Error()}
		result.Cache = Component{Reason: err.Error()}
		return
	}
	result.PriceVersionID = version.ID
	result.Currency = price.Currency
	tokens := Round(perThousand(event.Usage.InputTokens, price.InputPer1K) +
		perThousand(event.Usage.OutputTokens, price.OutputPer1K))
	cache := Round(perThousand(event.Usage.CacheReadTokens, price.CacheReadPer1K) +
		perThousand(event.Usage.CacheWriteTokens, price.CacheWritePer1K))
	if event.Retried() {
		result.Call = Component{Amount: 0, Known: true}
		result.Retry = Component{Amount: tokens, Known: true}
	} else {
		result.Call = Component{Amount: tokens, Known: true}
		result.Retry = Component{Amount: 0, Known: true}
	}
	result.Cache = Component{Amount: cache, Known: true}
}

func (e *Engine) toolCall(event domain.Event, result *EventCost) {
	result.Call = Component{Amount: 0, Known: true}
	result.Retry = Component{Amount: 0, Known: true}
	result.Cache = Component{Amount: 0, Known: true}
	if event.ToolCalls == nil || *event.ToolCalls <= 0 {
		result.ToolCost = Component{Reason: "tool call count missing"}
		return
	}
	price, version, err := e.Prices.Tool(event.Tool, event.Timestamp)
	if err != nil {
		result.ToolCost = Component{Reason: err.Error()}
		return
	}
	result.PriceVersionID = version.ID
	result.Currency = price.Currency
	result.ToolCost = Component{Amount: Round(price.PerCall * float64(*event.ToolCalls)), Known: true}
}

func total(components ...Component) Component {
	allKnown := true
	var sum float64
	var reason string
	for _, c := range components {
		if c.Known {
			sum += c.Amount
			continue
		}
		allKnown = false
		if reason == "" {
			reason = c.Reason
		}
	}
	if !allKnown {
		return Component{Amount: Round(sum), Reason: reason}
	}
	return Component{Amount: Round(sum), Known: true}
}

func collectReasons(result EventCost) []string {
	var reasons []string
	for _, c := range []Component{result.Call, result.Retry, result.Cache, result.ToolCost, result.Total} {
		if c.Known || c.Reason == "" {
			continue
		}
		seen := false
		for _, existing := range reasons {
			if existing == c.Reason {
				seen = true
				break
			}
		}
		if !seen {
			reasons = append(reasons, c.Reason)
		}
	}
	return reasons
}

func perThousand(tokens int64, price float64) float64 {
	return float64(tokens) / 1000 * price
}

func Round(v float64) float64 {
	return math.Round(v*1_000_000) / 1_000_000
}
