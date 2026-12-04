package policy_test

import (
	"testing"

	"audit-export/internal/policy"
)

func TestRBACRolePermissions(t *testing.T) {
	rbac := policy.NewRBAC(policy.DefaultRBACConfig())

	anon := rbac.ResolveFromHeaders("", "")
	if anon.Authenticated() || anon.Can(policy.PermView) {
		t.Fatalf("anonymous principal must have no access: %+v", anon)
	}

	viewer := rbac.ResolveFromHeaders("", "viewer")
	if !viewer.Can(policy.PermView) || viewer.Can(policy.PermExport) || viewer.Can(policy.PermDelete) {
		t.Fatalf("viewer permissions wrong: %+v", viewer)
	}

	auditor := rbac.ResolveFromHeaders("Bearer demo-token-auditor", "")
	if auditor.Role != "auditor" || !auditor.Can(policy.PermExport) || auditor.Can(policy.PermDelete) {
		t.Fatalf("auditor token resolution wrong: %+v", auditor)
	}

	admin := rbac.ResolveFromHeaders("Bearer demo-token-admin", "")
	if !admin.Can(policy.PermDelete) || !admin.Can(policy.PermConfig) {
		t.Fatalf("admin should hold all permissions: %+v", admin)
	}

	unknown := rbac.ResolveFromHeaders("Bearer not-a-real-token", "")
	if unknown.Authenticated() && unknown.Can(policy.PermView) {
		t.Fatal("unknown token must not grant permissions")
	}

	unknownRole := rbac.ResolveFromHeaders("", "superuser")
	if unknownRole.Can(policy.PermView) {
		t.Fatal("unknown role must not grant permissions")
	}
}

func TestDeletionAllowlistPartition(t *testing.T) {
	cfg := policy.DefaultDeletionConfig()
	allowed, rejected := cfg.ValidateFields([]string{
		"payload.prompt", "payload.api_key", "actor.email", "event_id",
		"payload.query", "payload.prompt", "",
	})
	wantAllowed := map[string]bool{"payload.prompt": true, "actor.email": true, "payload.query": true}
	if len(allowed) != 3 {
		t.Fatalf("allowed = %v", allowed)
	}
	for _, f := range allowed {
		if !wantAllowed[f] {
			t.Errorf("unexpected allowed field %q", f)
		}
	}
	wantRejected := map[string]bool{"payload.api_key": true, "event_id": true}
	if len(rejected) != 2 {
		t.Fatalf("rejected = %v", rejected)
	}
	for _, f := range rejected {
		if !wantRejected[f] {
			t.Errorf("unexpected rejected field %q", f)
		}
	}
	if cfg.Allowed("payload.token") {
		t.Fatal("payload.token must not be deletable")
	}
}
