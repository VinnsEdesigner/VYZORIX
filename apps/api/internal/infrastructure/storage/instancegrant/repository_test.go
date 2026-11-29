package instancegrant

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

// newRepo builds a repository over an in-memory schema matching migration 106 plus the users
// table the resolver falls back to.
func newRepo(t *testing.T) *Repository {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	for _, stmt := range []string{
		`CREATE TABLE users (id TEXT PRIMARY KEY, instance_role TEXT NOT NULL DEFAULT 'none', disabled_at INTEGER)`,
		`CREATE TABLE instance_grants (
id TEXT PRIMARY KEY, user_id TEXT NOT NULL, role TEXT NOT NULL,
granted_by TEXT, granted_at INTEGER NOT NULL, expires_at INTEGER,
reason TEXT, source TEXT NOT NULL, revoked_at INTEGER, revoked_by TEXT)`,
	} {
		if _, execErr := db.Exec(stmt); execErr != nil {
			t.Fatalf("schema: %v", execErr)
		}
	}

	return NewRepository(db)
}

func addUser(t *testing.T, repo *Repository, id, column string) {
	t.Helper()

	if _, err := repo.db.Exec(`INSERT INTO users (id, instance_role) VALUES (?, ?)`, id, column); err != nil {
		t.Fatalf("seed user: %v", err)
	}
}

func grant(t *testing.T, repo *Repository, id, userID string, role permission.InstanceRole, expires *time.Time) {
	t.Helper()

	if err := repo.Create(context.Background(), &Grant{
		ID: id, UserID: userID, Role: role, GrantedAt: time.Now(), ExpiresAt: expires, Source: SourceJIT,
	}); err != nil {
		t.Fatalf("grant: %v", err)
	}
}

// The regression that mattered: the guard reads this resolver, so a live JIT admin grant must
// resolve to admin even though the role column still says none.
func TestEffectiveRolePrefersLiveGrantOverColumn(t *testing.T) {
	repo := newRepo(t)
	addUser(t, repo, "u1", string(permission.InstanceNone))

	expiry := time.Now().Add(time.Hour)
	grant(t, repo, "g1", "u1", permission.InstanceAdmin, &expiry)

	got, err := repo.EffectiveRole(context.Background(), "u1")
	if err != nil {
		t.Fatalf("EffectiveRole: %v", err)
	}
	if got != permission.InstanceAdmin {
		t.Fatalf("role = %q, want instance_admin from the live grant", got)
	}
}

// An expired grant must not resolve, and the column must not resurrect it: a user with grant
// history has that history as their answer.
func TestEffectiveRoleIgnoresExpiredGrantAndStaleColumn(t *testing.T) {
	repo := newRepo(t)
	// The column still says admin — a demotion that cleared the grant but missed the column.
	addUser(t, repo, "u1", string(permission.InstanceAdmin))

	past := time.Now().Add(-time.Hour)
	grant(t, repo, "g1", "u1", permission.InstanceAdmin, &past)

	got, err := repo.EffectiveRole(context.Background(), "u1")
	if err != nil {
		t.Fatalf("EffectiveRole: %v", err)
	}
	if got != permission.InstanceNone {
		t.Fatalf("role = %q, want none: an expired grant must not be revived by the column", got)
	}
}

// A revoked grant must not resolve either.
func TestEffectiveRoleIgnoresRevokedGrant(t *testing.T) {
	repo := newRepo(t)
	addUser(t, repo, "u1", string(permission.InstanceNone))
	grant(t, repo, "g1", "u1", permission.InstanceAdmin, nil)

	if err := repo.RevokeAllLiveForUser(context.Background(), "u1", "actor", time.Now()); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	got, _ := repo.EffectiveRole(context.Background(), "u1")
	if got != permission.InstanceNone {
		t.Fatalf("role = %q, want none after revoke", got)
	}
}

// The column is still honoured for an account with no grant history, so a pre-migration row
// keeps working.
func TestEffectiveRoleFallsBackToColumnWithoutHistory(t *testing.T) {
	repo := newRepo(t)
	addUser(t, repo, "legacy", string(permission.InstanceAdmin))

	got, err := repo.EffectiveRole(context.Background(), "legacy")
	if err != nil {
		t.Fatalf("EffectiveRole: %v", err)
	}
	if got != permission.InstanceAdmin {
		t.Fatalf("role = %q, want instance_admin from the column", got)
	}
}

// CountAdmins must see grant-only admins. Counting the column made them invisible, which let
// the last-admin guard permit a change that left nobody able to administer the deployment.
func TestCountAdminsSeesGrantOnlyAdmins(t *testing.T) {
	repo := newRepo(t)
	addUser(t, repo, "column-admin", string(permission.InstanceAdmin))
	addUser(t, repo, "grant-admin", string(permission.InstanceNone))

	expiry := time.Now().Add(time.Hour)
	grant(t, repo, "g1", "grant-admin", permission.InstanceAdmin, &expiry)

	count, err := repo.CountAdmins(context.Background())
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1 (the grant-only admin; the column admin has no grant)", count)
	}
}

// A disabled admin does not count: they cannot sign in, so they are not an administrator.
func TestCountAdminsExcludesDisabled(t *testing.T) {
	repo := newRepo(t)
	addUser(t, repo, "u1", string(permission.InstanceNone))

	if _, err := repo.db.Exec(`UPDATE users SET disabled_at = 1 WHERE id = 'u1'`); err != nil {
		t.Fatalf("disable: %v", err)
	}
	grant(t, repo, "g1", "u1", permission.InstanceAdmin, nil)

	count, _ := repo.CountAdmins(context.Background())
	if count != 0 {
		t.Fatalf("count = %d, want 0 for a disabled admin", count)
	}
}

// ListLiveRoles returns the whole set in one query, which the admins listing uses.
func TestListLiveRoles(t *testing.T) {
	repo := newRepo(t)
	addUser(t, repo, "a", string(permission.InstanceNone))
	addUser(t, repo, "v", string(permission.InstanceNone))

	grant(t, repo, "g1", "a", permission.InstanceAdmin, nil)
	grant(t, repo, "g2", "v", permission.InstanceViewer, nil)

	roles, err := repo.ListLiveRoles(context.Background())
	if err != nil {
		t.Fatalf("ListLiveRoles: %v", err)
	}
	if roles["a"] != permission.InstanceAdmin || roles["v"] != permission.InstanceViewer {
		t.Fatalf("roles = %v", roles)
	}
}
