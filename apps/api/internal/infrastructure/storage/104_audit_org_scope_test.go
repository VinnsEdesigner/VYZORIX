package storage

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func auditMigrationTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE TABLE audit_logs (id TEXT PRIMARY KEY, user_id TEXT, action TEXT NOT NULL, created_at INTEGER NOT NULL)`); err != nil {
		t.Fatalf("create audit_logs: %v", err)
	}
	return db
}

func TestAuditOrgScopeMigrationAddsColumnAndIndex(t *testing.T) {
	db := auditMigrationTestDB(t)

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := migrateAuditOrgScope(tx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	assertColumnExists(t, db, "audit_logs", "org_id")
	assertIndexExists(t, db, "idx_audit_org_created")
}

func TestAuditOrgScopeMigrationIsIdempotent(t *testing.T) {
	db := auditMigrationTestDB(t)

	for i := 0; i < 2; i++ {
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("begin %d: %v", i, err)
		}
		if err := migrateAuditOrgScope(tx); err != nil {
			t.Fatalf("migrate %d: %v", i, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit %d: %v", i, err)
		}
	}

	assertColumnExists(t, db, "audit_logs", "org_id")
}

func assertColumnExists(t *testing.T, db *sql.DB, table, column string) {
	t.Helper()

	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		t.Fatalf("table info: %v", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue sql.NullString
			primaryKey   int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan table info: %v", err)
		}
		if name == column {
			return
		}
	}
	t.Fatalf("column %s.%s does not exist", table, column)
}

func assertIndexExists(t *testing.T, db *sql.DB, index string) {
	t.Helper()

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, index).Scan(&count); err != nil {
		t.Fatalf("index check: %v", err)
	}
	if count != 1 {
		t.Fatalf("index %s does not exist", index)
	}
}
