package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestFreshDatabaseHasNoLegacyUserRole proves a database created from migrations does not
// recreate users.role. The column was dead (Go reads instance_role), so leaving it in the
// CREATE TABLE would quietly bring it back in every new environment.
func TestFreshDatabaseHasNoLegacyUserRole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")

	db, err := Open(&Config{Path: path, Backend: BackendSQLite})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()

	cols, err := columnsOf(db.DB(), "users")
	if err != nil {
		t.Fatalf("columns: %v", err)
	}

	for _, c := range cols {
		if c == "role" {
			t.Fatalf("fresh database recreated the dead users.role column")
		}
	}

	// instance_role is the real one and must still be present.
	var found bool
	for _, c := range cols {
		if c == "instance_role" {
			found = true
		}
	}
	if !found {
		t.Fatalf("instance_role missing from a fresh users table: %v", cols)
	}
}

func columnsOf(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var (
			cid, notnull, pk int
			name, ctype      string
			dflt             sql.NullString
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out = append(out, name)
	}

	return out, rows.Err()
}
