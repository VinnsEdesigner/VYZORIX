package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

// newTestElevationDB is the shared scoped-permission fixture, which now includes the
// permission_elevations table so ListEffective can fold live loans in.
func newTestElevationDB(t *testing.T) *sql.DB {
	t.Helper()

	return newTestResourcePermissionDB(t)
}

func hasScope(perms []*permission.ResourcePermission, action permission.Action, scope string) bool {
	for _, p := range perms {
		for _, a := range p.Actions {
			if a == action && p.Scope == scope {
				return true
			}
		}
	}

	return false
}

func TestGrantRepositoryElevationLifecycle(t *testing.T) {
	repo := NewGrantRepository(newTestElevationDB(t))
	ctx := context.Background()
	now := time.Now().UnixMilli()

	e := &permission.Elevation{
		ID:        "elev-1",
		OrgID:     "org-1",
		UserID:    "u-1",
		Action:    permission.ActionDevicesShellWrite,
		Scope:     "devices:dev-1",
		GrantedBy: "admin-1",
		GrantedAt: now,
		ExpiresAt: now + int64(time.Hour/time.Millisecond),
		Reason:    "debug session",
	}
	if err := repo.CreateElevation(ctx, e); err != nil {
		t.Fatalf("CreateElevation: %v", err)
	}

	perms, err := repo.ListEffective(ctx, "u-1", "org-1")
	if err != nil {
		t.Fatalf("ListEffective: %v", err)
	}
	if !hasScope(perms, permission.ActionDevicesShellWrite, "devices:dev-1") {
		t.Fatalf("live elevation missing from effective grants: %+v", perms)
	}

	for _, p := range perms {
		if p.Scope == "devices:dev-1" && p.ExpiresAt == 0 {
			t.Fatal("elevation folded into the effective set without an expiry")
		}
	}

	// Isolation: another user and another org must not see it.
	if other, _ := repo.ListEffective(ctx, "u-2", "org-1"); hasScope(other, permission.ActionDevicesShellWrite, "devices:dev-1") {
		t.Fatal("elevation leaked to another user")
	}
	if other, _ := repo.ListEffective(ctx, "u-1", "org-2"); hasScope(other, permission.ActionDevicesShellWrite, "devices:dev-1") {
		t.Fatal("elevation leaked to another organisation")
	}

	revoked, err := repo.RevokeElevation(ctx, "elev-1", "admin-1")
	if err != nil {
		t.Fatalf("RevokeElevation: %v", err)
	}
	if !revoked {
		t.Fatal("RevokeElevation reported no row")
	}

	perms, err = repo.ListEffective(ctx, "u-1", "org-1")
	if err != nil {
		t.Fatalf("ListEffective after revoke: %v", err)
	}
	if hasScope(perms, permission.ActionDevicesShellWrite, "devices:dev-1") {
		t.Fatal("revoked elevation is still effective")
	}

	list, err := repo.ListElevations(ctx, "org-1", "")
	if err != nil {
		t.Fatalf("ListElevations: %v", err)
	}
	if len(list) != 1 || list[0].RevokedAt == 0 || list[0].RevokedBy != "admin-1" {
		t.Fatalf("revoked elevation not recorded in history: %+v", list)
	}
}

func TestGrantRepositoryElevationCreateInvalidatesCache(t *testing.T) {
	cache := permission.NewCache(time.Hour)
	repo := NewGrantRepositoryWithCache(newTestElevationDB(t), cache)
	ctx := context.Background()
	now := time.Now()

	// Prime the cache with an empty set.
	if _, err := repo.ListEffective(ctx, "u-1", "org-1"); err != nil {
		t.Fatalf("prime: %v", err)
	}

	e := &permission.Elevation{
		ID: "elev-2", OrgID: "org-1", UserID: "u-1", Action: permission.ActionDevicesShellWrite,
		Scope: "devices:*", GrantedBy: "admin-1", GrantedAt: now.UnixMilli(),
		ExpiresAt: now.Add(time.Hour).UnixMilli(),
	}
	if err := repo.CreateElevation(ctx, e); err != nil {
		t.Fatalf("CreateElevation: %v", err)
	}

	perms, err := repo.ListEffective(ctx, "u-1", "org-1")
	if err != nil {
		t.Fatalf("ListEffective: %v", err)
	}
	if !hasScope(perms, permission.ActionDevicesShellWrite, "devices:*") {
		t.Fatal("cache was not invalidated after creating an elevation")
	}
}

func TestGrantRepositoryElevationExpiryDropsFromCache(t *testing.T) {
	cache := permission.NewCache(time.Hour)
	repo := NewGrantRepositoryWithCache(newTestElevationDB(t), cache)
	ctx := context.Background()
	now := time.Now()

	e := &permission.Elevation{
		ID: "elev-3", OrgID: "org-1", UserID: "u-1", Action: permission.ActionDevicesShellWrite,
		Scope: "devices:*", GrantedBy: "admin-1", GrantedAt: now.UnixMilli(),
		ExpiresAt: now.Add(40 * time.Millisecond).UnixMilli(),
	}
	if err := repo.CreateElevation(ctx, e); err != nil {
		t.Fatalf("CreateElevation: %v", err)
	}

	perms, err := repo.ListEffective(ctx, "u-1", "org-1")
	if err != nil {
		t.Fatalf("ListEffective: %v", err)
	}
	if !hasScope(perms, permission.ActionDevicesShellWrite, "devices:*") {
		t.Fatal("live elevation not effective")
	}

	time.Sleep(90 * time.Millisecond)

	// The 1h cache still holds the row; the read must drop it because the clock has.
	perms, err = repo.ListEffective(ctx, "u-1", "org-1")
	if err != nil {
		t.Fatalf("ListEffective after expiry: %v", err)
	}
	if hasScope(perms, permission.ActionDevicesShellWrite, "devices:*") {
		t.Fatal("expired elevation survived the cache")
	}
}
