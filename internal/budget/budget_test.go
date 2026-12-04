package budget_test

import (
	"errors"
	"testing"

	"costattribution/internal/budget"
	"costattribution/internal/domain"
	"costattribution/internal/testutil"
)

func TestResolveApprovedBudget(t *testing.T) {
	resolver, err := budget.New(testutil.Budgets())
	if err != nil {
		t.Fatal(err)
	}
	asOf := testutil.At("2026-03-01T00:00:00Z")
	jan, err := resolver.At(domain.ScopeTeam, "growth", testutil.At("2026-01-15T00:00:00Z"), asOf)
	if err != nil {
		t.Fatal(err)
	}
	if jan.ID != "team-growth-jan" || jan.Amount != 10 {
		t.Fatalf("wrong January budget: %+v", jan)
	}
	feb, err := resolver.At(domain.ScopeTeam, "growth", testutil.At("2026-02-15T00:00:00Z"), asOf)
	if err != nil {
		t.Fatal(err)
	}
	if feb.ID != "team-growth-feb" || feb.Amount != 12 {
		t.Fatalf("wrong February budget: %+v", feb)
	}
	if _, err := resolver.At(domain.ScopeTeam, "unknown", testutil.At("2026-01-15T00:00:00Z"), asOf); !errors.Is(err, budget.ErrNoBudget) {
		t.Fatalf("missing budget should be explicit: %v", err)
	}
}

func TestAffectedBudgetOnlyChangedMonth(t *testing.T) {
	oldResolver, err := budget.New(testutil.Budgets())
	if err != nil {
		t.Fatal(err)
	}
	changed := testutil.Budgets()
	changed[1].Amount = 20
	newResolver, err := budget.New(changed)
	if err != nil {
		t.Fatal(err)
	}
	affected := budget.Affected(oldResolver, newResolver)
	if len(affected) != 1 {
		t.Fatalf("expected one affected interval: %+v", affected)
	}
	if affected[0].From.Format("2006-01-02") != "2026-02-01" ||
		affected[0].To.Format("2006-01-02") != "2026-03-01" {
		t.Fatalf("budget change leaked outside February: %+v", affected[0])
	}
}

func TestBudgetApprovalRequired(t *testing.T) {
	pending := domain.Budget{
		ID: "pending", Scope: domain.ScopeTeam, Key: "growth",
		EffectiveFrom: testutil.At("2026-01-01T00:00:00Z"),
		Amount:        30, Currency: "USD",
		Approval: domain.Approval{Status: "pending"},
	}
	resolver, err := budget.New([]domain.Budget{pending})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resolver.At(domain.ScopeTeam, "growth", testutil.At("2026-01-15T00:00:00Z"), testutil.At("2026-03-01T00:00:00Z")); !errors.Is(err, budget.ErrNoBudget) {
		t.Fatalf("pending budget must not resolve: %v", err)
	}
}
