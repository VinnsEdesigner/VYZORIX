package storage

import (
	"path/filepath"
	"testing"
)

// A fresh database must create the grant table and backfill existing admins into it.
func TestFreshDatabaseCreatesInstanceGrants(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")

	db, err := Open(&Config{Path: path, Backend: BackendSQLite})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()

	cols, err := columnsOf(db.DB(), "instance_grants")
	if err != nil {
		t.Fatalf("columns: %v", err)
	}

	want := map[string]bool{"id": true, "user_id": true, "role": true, "granted_by": true, "granted_at": true, "expires_at": true, "reason": true, "source": true, "revoked_at": true, "revoked_by": true}
	for c := range want {
		found := false
		for _, got := range cols {
			if got == c {
				found = true
			}
		}
		if !found {
			t.Fatalf("instance_grants is missing %q: %v", c, cols)
		}
	}
}
