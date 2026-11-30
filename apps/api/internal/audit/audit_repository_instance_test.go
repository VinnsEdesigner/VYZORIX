package audit

import (
	"context"
	"testing"
)

// TestAuditRepositoryInstanceScopeExcludesTenantsAndPersonalRows proves the instance filter is
// a real predicate, not an unscoped read: it returns only deployment-level admin actions and
// never a tenant's row or a personal auth event. It exercises the list, count, facet and
// volume builders, which each build their own WHERE clause.
func TestAuditRepositoryInstanceScopeExcludesTenantsAndPersonalRows(t *testing.T) {
	repo := NewRepository(auditTestDB(t))

	logAuditEntry(t, repo, Entry{Action: ActionAdminAction, ActorEmail: "root@acme.io"}) // instance
	logAuditEntry(t, repo, Entry{OrgID: "org-a", Action: ActionAdminAction})            // org admin action
	logAuditEntry(t, repo, Entry{Action: ActionLoginSuccess, UserID: "u-1"})            // personal auth
	logAuditEntry(t, repo, Entry{OrgID: "org-a", Action: ActionMemberRoleChanged})      // org access

	q := Query{InstanceOnly: true}

	entries, err := repo.List(context.Background(), q)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("instance entries = %d, want 1", len(entries))
	}
	if entries[0].Action != ActionAdminAction || entries[0].OrgID != "" {
		t.Fatalf("instance row = %+v, want an org-less admin action", entries[0])
	}

	total, err := repo.Count(context.Background(), q)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if total != 1 {
		t.Fatalf("instance count = %d, want 1", total)
	}

	facets, err := repo.Facets(context.Background(), q)
	if err != nil {
		t.Fatalf("facets: %v", err)
	}
	if len(facets.Actions) != 1 || facets.Actions[0].Value != string(ActionAdminAction) {
		t.Fatalf("instance facets = %+v, want only admin_action", facets.Actions)
	}

	volume, err := repo.Volume(context.Background(), q, VolumeByResult, 60_000)
	if err != nil {
		t.Fatalf("volume: %v", err)
	}
	if volume.Total != 1 {
		t.Fatalf("instance volume total = %d, want 1", volume.Total)
	}
}
