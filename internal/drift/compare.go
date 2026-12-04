package drift

import (
	"net/url"
	"strings"

	"github.com/lsafjasf/driftguard/internal/model"
)

func diffRoutes(base, actual []model.Route, tenant, now string, _ eventIndex) []model.Drift {
	baseByID := map[string]model.Route{}
	for _, r := range base {
		baseByID[r.ID] = r
	}
	actualByID := map[string]model.Route{}
	for _, r := range actual {
		actualByID[r.ID] = r
	}
	var out []model.Drift
	for _, b := range base {
		a, ok := actualByID[b.ID]
		if !ok {
			out = append(out, newDrift(tenant, model.DimensionRoute, b.ID, b.Name, "",
				"routes["+b.ID+"]", model.ChangeRemoved, b, nil, model.SeverityHigh, now))
			continue
		}
		out = append(out, diffRouteFields(b, a, tenant, now)...)
	}
	for _, a := range actual {
		if _, ok := baseByID[a.ID]; ok {
			continue
		}
		out = append(out, newDrift(tenant, model.DimensionRoute, a.ID, a.Name, "",
			"routes["+a.ID+"]", model.ChangeAdded, nil, a, routeAddedSeverity(a), now))
	}
	return out
}

func diffRouteFields(b, a model.Route, tenant, now string) []model.Drift {
	var out []model.Drift
	path := "routes[" + b.ID + "]"
	add := func(field string, bv, av any, sev model.Severity) {
		out = append(out, newDrift(tenant, model.DimensionRoute, b.ID, b.Name, field,
			path+"."+field, model.ChangeChanged, bv, av, sev, now))
	}
	if b.Method != a.Method {
		add("method", b.Method, a.Method, model.SeverityHigh)
	}
	if b.Path != a.Path {
		add("path", b.Path, a.Path, model.SeverityHigh)
	}
	if b.Upstream != a.Upstream {
		add("upstream", b.Upstream, a.Upstream, model.SeverityHigh)
	}
	if b.ModelID != a.ModelID {
		add("modelId", b.ModelID, a.ModelID, model.SeverityHigh)
	}
	if b.TimeoutMS != a.TimeoutMS {
		add("timeoutMs", b.TimeoutMS, a.TimeoutMS, model.SeverityLow)
	}
	if b.RateLimitRPM != a.RateLimitRPM {
		add("rateLimitRpm", b.RateLimitRPM, a.RateLimitRPM, model.SeverityLow)
	}
	if b.Enabled != a.Enabled {
		sev := model.SeverityMedium
		if !a.Enabled {
			sev = model.SeverityCritical
		}
		add("enabled", b.Enabled, a.Enabled, sev)
	}
	return out
}

func routeAddedSeverity(r model.Route) model.Severity {
	u, err := url.Parse(r.Upstream)
	if err == nil && isLoopbackOrPrivate(u.Hostname()) {
		return model.SeverityMedium
	}
	return model.SeverityHigh
}

func isLoopbackOrPrivate(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "10.") ||
		strings.HasPrefix(host, "192.168.") || strings.HasPrefix(host, "172.16.") || strings.HasPrefix(host, "172.") {
		return true
	}
	return false
}

func diffPrompts(base, actual []model.Prompt, tenant, now string, _ eventIndex) []model.Drift {
	baseByID := map[string]model.Prompt{}
	for _, p := range base {
		baseByID[p.ID] = p
	}
	actualByID := map[string]model.Prompt{}
	for _, p := range actual {
		actualByID[p.ID] = p
	}
	var out []model.Drift
	for _, b := range base {
		a, ok := actualByID[b.ID]
		if !ok {
			out = append(out, newDrift(tenant, model.DimensionPrompt, b.ID, b.Name, "",
				"prompts["+b.ID+"]", model.ChangeRemoved, b, nil, model.SeverityHigh, now))
			continue
		}
		path := "prompts[" + b.ID + "]"
		add := func(field string, bv, av any, sev model.Severity) {
			out = append(out, newDrift(tenant, model.DimensionPrompt, b.ID, b.Name, field,
				path+"."+field, model.ChangeChanged, bv, av, sev, now))
		}
		if b.Name != a.Name {
			add("name", b.Name, a.Name, model.SeverityLow)
		}
		if b.Version != a.Version {
			add("version", b.Version, a.Version, model.SeverityMedium)
		}
		if b.Template != a.Template {
			sev := model.SeverityHigh
			if markers := RiskMarkersOf(a.Template); len(markers) > 0 {
				sev = model.SeverityCritical
			}
			add("template", b.Template, a.Template, sev)
		}
		if b.ModelID != a.ModelID {
			add("modelId", b.ModelID, a.ModelID, model.SeverityHigh)
		}
		if b.Active != a.Active {
			add("active", b.Active, a.Active, model.SeverityMedium)
		}
	}
	for _, a := range actual {
		if _, ok := baseByID[a.ID]; ok {
			continue
		}
		sev := model.SeverityMedium
		if markers := RiskMarkersOf(a.Template); len(markers) > 0 {
			sev = model.SeverityCritical
		}
		out = append(out, newDrift(tenant, model.DimensionPrompt, a.ID, a.Name, "",
			"prompts["+a.ID+"]", model.ChangeAdded, nil, a, sev, now))
	}
	return out
}

func diffModels(base, actual []model.Model, tenant, now string, _ eventIndex) []model.Drift {
	baseByID := map[string]model.Model{}
	for _, m := range base {
		baseByID[m.ID] = m
	}
	actualByID := map[string]model.Model{}
	for _, m := range actual {
		actualByID[m.ID] = m
	}
	var out []model.Drift
	for _, b := range base {
		a, ok := actualByID[b.ID]
		if !ok {
			out = append(out, newDrift(tenant, model.DimensionModel, b.ID, b.DisplayName, "",
				"models["+b.ID+"]", model.ChangeRemoved, b, nil, model.SeverityHigh, now))
			continue
		}
		path := "models[" + b.ID + "]"
		add := func(field string, bv, av any, sev model.Severity) {
			out = append(out, newDrift(tenant, model.DimensionModel, b.ID, b.DisplayName, field,
				path+"."+field, model.ChangeChanged, bv, av, sev, now))
		}
		if b.Provider != a.Provider {
			add("provider", b.Provider, a.Provider, model.SeverityHigh)
		}
		if b.DisplayName != a.DisplayName {
			add("displayName", b.DisplayName, a.DisplayName, model.SeverityLow)
		}
		if b.ContextWindow != a.ContextWindow {
			add("contextWindow", b.ContextWindow, a.ContextWindow, model.SeverityMedium)
		}
		if b.MaxTokens != a.MaxTokens {
			add("maxTokens", b.MaxTokens, a.MaxTokens, model.SeverityLow)
		}
		if b.Temperature != a.Temperature {
			add("temperature", b.Temperature, a.Temperature, model.SeverityMedium)
		}
		if b.CostPer1K != a.CostPer1K {
			add("costPer1kInput", b.CostPer1K, a.CostPer1K, model.SeverityMedium)
		}
		if b.Enabled != a.Enabled {
			sev := model.SeverityMedium
			if !a.Enabled {
				sev = model.SeverityCritical
			}
			add("enabled", b.Enabled, a.Enabled, sev)
		}
	}
	for _, a := range actual {
		if _, ok := baseByID[a.ID]; ok {
			continue
		}
		out = append(out, newDrift(tenant, model.DimensionModel, a.ID, a.DisplayName, "",
			"models["+a.ID+"]", model.ChangeAdded, nil, a, model.SeverityHigh, now))
	}
	return out
}

func diffTools(base, actual []model.ToolPermission, tenant, now string, _ eventIndex) []model.Drift {
	baseByName := map[string]model.ToolPermission{}
	for _, t := range base {
		baseByName[t.ToolName] = t
	}
	actualByName := map[string]model.ToolPermission{}
	for _, t := range actual {
		actualByName[t.ToolName] = t
	}
	var out []model.Drift
	for _, b := range base {
		a, ok := actualByName[b.ToolName]
		if !ok {
			out = append(out, newDrift(tenant, model.DimensionTool, b.ToolName, b.DisplayName, "",
				"toolPermissions["+b.ToolName+"]", model.ChangeRemoved, b, nil, model.SeverityHigh, now))
			continue
		}
		path := "toolPermissions[" + b.ToolName + "]"
		if b.Allowed != a.Allowed {
			sev := model.SeverityMedium
			if !b.Allowed && a.Allowed {
				sev = model.SeverityCritical
			}
			out = append(out, newDrift(tenant, model.DimensionTool, b.ToolName, b.DisplayName, "allowed",
				path+".allowed", model.ChangeChanged, b.Allowed, a.Allowed, sev, now))
		}
		if !sameStringSet(b.Scopes, a.Scopes) {
			sev := model.SeverityMedium
			for _, scope := range addedScopes(b.Scopes, a.Scopes) {
				if scope == "execute" || scope == "admin" {
					sev = model.SeverityHigh
				}
			}
			out = append(out, newDrift(tenant, model.DimensionTool, b.ToolName, b.DisplayName, "scopes",
				path+".scopes", model.ChangeChanged, b.Scopes, a.Scopes, sev, now))
		}
		if b.RiskLevel != a.RiskLevel {
			out = append(out, newDrift(tenant, model.DimensionTool, b.ToolName, b.DisplayName, "riskLevel",
				path+".riskLevel", model.ChangeChanged, b.RiskLevel, a.RiskLevel, model.SeverityHigh, now))
		}
		if b.RequireApproval != a.RequireApproval {
			out = append(out, newDrift(tenant, model.DimensionTool, b.ToolName, b.DisplayName, "requireApproval",
				path+".requireApproval", model.ChangeChanged, b.RequireApproval, a.RequireApproval, model.SeverityMedium, now))
		}
	}
	for _, a := range actual {
		if _, ok := baseByName[a.ToolName]; ok {
			continue
		}
		sev := model.SeverityMedium
		if a.Allowed && (a.RiskLevel == "high" || a.RiskLevel == "critical") {
			sev = model.SeverityCritical
		}
		out = append(out, newDrift(tenant, model.DimensionTool, a.ToolName, a.DisplayName, "",
			"toolPermissions["+a.ToolName+"]", model.ChangeAdded, nil, a, sev, now))
	}
	return out
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		seen[s]--
		if seen[s] < 0 {
			return false
		}
	}
	return true
}

func addedScopes(before, after []string) []string {
	base := map[string]bool{}
	for _, s := range before {
		base[s] = true
	}
	var added []string
	for _, s := range after {
		if !base[s] {
			added = append(added, s)
		}
	}
	return added
}
