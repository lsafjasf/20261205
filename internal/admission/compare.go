package admission

import (
	"fmt"
	"strconv"
	"strings"
)

// compareVersion returns -1, 0 or 1 comparing dotted numeric versions
// such as "v1.2.0" against "v1.10". Empty strings compare lower.
func compareVersion(a, b string) int {
	pa := parseVersion(a)
	pb := parseVersion(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func missingStrings(have, want []string) []string {
	set := make(map[string]bool, len(have))
	for _, h := range have {
		set[h] = true
	}
	var miss []string
	for _, w := range want {
		if !set[w] {
			miss = append(miss, w)
		}
	}
	return miss
}

// EvaluateSupplier compares one supplier's evidence against the review
// requirements. Dimensions without evidence are reported as missing;
// no default score is substituted.
func EvaluateSupplier(req Requirements, s Supplier) SupplierResult {
	res := SupplierResult{SupplierID: s.ID}
	res.Outcomes = append(res.Outcomes,
		evalRegions(req, s),
		evalCapabilities(req, s),
		evalPrice(req, s),
		evalRecovery(req, s),
		evalCompatibility(req, s),
	)
	res.Eligible = true
	for _, o := range res.Outcomes {
		if o.Status != OutcomePass {
			res.Eligible = false
			break
		}
	}
	return res
}

func evalRegions(req Requirements, s Supplier) DimensionOutcome {
	if len(s.Evidence.Regions) == 0 {
		return DimensionOutcome{Dimension: DimRegion, Status: OutcomeMissing, Detail: "no region evidence submitted"}
	}
	if miss := missingStrings(s.Evidence.Regions, req.RequiredRegions); len(miss) > 0 {
		return DimensionOutcome{Dimension: DimRegion, Status: OutcomeFail, Detail: "missing regions: " + strings.Join(miss, ",")}
	}
	return DimensionOutcome{Dimension: DimRegion, Status: OutcomePass}
}

func evalCapabilities(req Requirements, s Supplier) DimensionOutcome {
	if len(s.Evidence.Capabilities) == 0 {
		return DimensionOutcome{Dimension: DimCapability, Status: OutcomeMissing, Detail: "no capability evidence submitted"}
	}
	if miss := missingStrings(s.Evidence.Capabilities, req.RequiredCapabilities); len(miss) > 0 {
		return DimensionOutcome{Dimension: DimCapability, Status: OutcomeFail, Detail: "missing capabilities: " + strings.Join(miss, ",")}
	}
	return DimensionOutcome{Dimension: DimCapability, Status: OutcomePass}
}

func evalPrice(req Requirements, s Supplier) DimensionOutcome {
	if s.Evidence.PriceVersion == "" {
		return DimensionOutcome{Dimension: DimPrice, Status: OutcomeMissing, Detail: "no price version submitted"}
	}
	if compareVersion(s.Evidence.PriceVersion, req.MinPriceVersion) < 0 {
		return DimensionOutcome{Dimension: DimPrice, Status: OutcomeFail,
			Detail: fmt.Sprintf("price version %s below required %s", s.Evidence.PriceVersion, req.MinPriceVersion)}
	}
	return DimensionOutcome{Dimension: DimPrice, Status: OutcomePass}
}

func evalRecovery(req Requirements, s Supplier) DimensionOutcome {
	if s.Evidence.Recovery == nil {
		return DimensionOutcome{Dimension: DimRecovery, Status: OutcomeMissing, Detail: "no recovery metrics submitted"}
	}
	r := s.Evidence.Recovery
	if r.RTOMinutes > req.MaxRTOMinutes || r.RPOMinutes > req.MaxRPOMinutes {
		return DimensionOutcome{Dimension: DimRecovery, Status: OutcomeFail,
			Detail: fmt.Sprintf("rto %dm/%dm rpo %dm/%dm exceed limits", r.RTOMinutes, req.MaxRTOMinutes, r.RPOMinutes, req.MaxRPOMinutes)}
	}
	return DimensionOutcome{Dimension: DimRecovery, Status: OutcomePass}
}

func evalCompatibility(req Requirements, s Supplier) DimensionOutcome {
	if s.Evidence.Compatibility == nil {
		return DimensionOutcome{Dimension: DimCompatibility, Status: OutcomeMissing, Detail: "no compatibility sample available"}
	}
	c := s.Evidence.Compatibility
	if len(c.Failed) > 0 {
		return DimensionOutcome{Dimension: DimCompatibility, Status: OutcomeFail, Detail: "failed endpoints: " + strings.Join(c.Failed, ",")}
	}
	if compareVersion(c.APIVersion, req.MinAPIVersion) < 0 {
		return DimensionOutcome{Dimension: DimCompatibility, Status: OutcomeFail,
			Detail: fmt.Sprintf("api version %s below required %s", c.APIVersion, req.MinAPIVersion)}
	}
	return DimensionOutcome{Dimension: DimCompatibility, Status: OutcomePass}
}

// ApplyExceptions converts missing/fail outcomes covered by a signed
// exception into waived outcomes and recomputes eligibility.
func ApplyExceptions(res SupplierResult, exceptions []Exception) SupplierResult {
	signed := make(map[string]bool)
	for _, e := range exceptions {
		if e.SupplierID == res.SupplierID && e.SignedBy != "" {
			signed[e.Dimension] = true
		}
	}
	for i, o := range res.Outcomes {
		if (o.Status == OutcomeMissing || o.Status == OutcomeFail) && signed[o.Dimension] {
			res.Outcomes[i].Status = OutcomeWaived
		}
	}
	res.Eligible = true
	for _, o := range res.Outcomes {
		if o.Status != OutcomePass && o.Status != OutcomeWaived {
			res.Eligible = false
			break
		}
	}
	return res
}
