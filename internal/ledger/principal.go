package ledger

import "sync"

type PrincipalRegistry struct {
	mu         sync.RWMutex
	principals map[string]Principal
	tokens     map[string]string
}

func AllPermissions() map[Permission]bool {
	return map[Permission]bool{
		PermissionOccupancyRead:      true,
		PermissionAuditRead:          true,
		PermissionAccountWrite:       true,
		PermissionReservationCreate:  true,
		PermissionSettlementWrite:    true,
		PermissionLateBillAppend:     true,
		PermissionSettlementSuccess:  true,
		PermissionSettlementFailed:   true,
		PermissionSettlementCanceled: true,
		PermissionSettlementDegraded: true,
	}
}

func NewDefaultPrincipalRegistry() *PrincipalRegistry {
	finance := Principal{
		ID:          "finance-admin",
		Name:        "财务管理员",
		Roles:       []string{"finance", "admin"},
		Permissions: AllPermissions(),
	}
	operator := Principal{
		ID:    "settlement-operator",
		Name:  "结算操作员",
		Roles: []string{"operator"},
		Permissions: map[Permission]bool{
			PermissionOccupancyRead:      true,
			PermissionReservationCreate:  true,
			PermissionSettlementWrite:    true,
			PermissionSettlementSuccess:  true,
			PermissionSettlementDegraded: true,
			PermissionLateBillAppend:     true,
		},
	}
	viewer := Principal{
		ID:          "occupancy-viewer",
		Name:        "占用只读访客",
		Roles:       []string{"viewer"},
		Permissions: map[Permission]bool{PermissionOccupancyRead: true},
	}
	auditor := Principal{
		ID:    "audit-auditor",
		Name:  "审计员",
		Roles: []string{"auditor"},
		Permissions: map[Permission]bool{
			PermissionOccupancyRead: true,
			PermissionAuditRead:     true,
		},
	}
	registry := &PrincipalRegistry{
		principals: make(map[string]Principal),
		tokens:     make(map[string]string),
	}
	for _, principal := range []Principal{finance, operator, viewer, auditor} {
		registry.principals[principal.ID] = principal
	}
	registry.tokens["finance-token"] = finance.ID
	registry.tokens["operator-token"] = operator.ID
	registry.tokens["viewer-token"] = viewer.ID
	registry.tokens["auditor-token"] = auditor.ID
	return registry
}

func (r *PrincipalRegistry) Get(id string) (Principal, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	principal, exists := r.principals[id]
	return principal, exists
}

func (r *PrincipalRegistry) Authenticate(token string) (Principal, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, exists := r.tokens[token]
	if !exists {
		return Principal{}, false
	}
	return r.principals[id], true
}

func CanSettleSettlement(principal Principal, outcome Outcome) bool {
	return principal.Can(PermissionSettlementWrite) || principal.Can(SettlementPermission(outcome))
}

func CanDeliverSettlement(principal Principal, outcome Outcome) bool {
	return principal.Can(SettlementPermission(outcome))
}
