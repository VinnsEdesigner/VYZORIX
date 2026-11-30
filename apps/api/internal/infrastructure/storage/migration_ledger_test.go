package storage

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func openLedgerTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// TestLedgerIsKeyedByName pins the ledger contract: a step is applied once per
// database and is identified by name, so reordering or renaming its Go function
// can never re-run it.
func TestLedgerIsKeyedByName(t *testing.T) {
	db := openLedgerTestDB(t)

	if err := createMigrationsTable(db); err != nil {
		t.Fatalf("createMigrationsTable: %v", err)
	}

	var shape string
	if err := db.QueryRow(`SELECT group_concat(name, ',') FROM (SELECT name FROM pragma_table_info('schema_migrations') ORDER BY cid)`).Scan(&shape); err != nil {
		t.Fatalf("ledger shape: %v", err)
	}
	if shape != "name,seq,applied_at" {
		t.Fatalf("ledger columns = %q, want name,seq,applied_at", shape)
	}
}

// TestLegacyLedgerCarriesOverAppliedSet converts a version-keyed ledger. The old
// runner skipped every step at or below the highest recorded version, so that
// number alone describes the applied set — including versions 92 and 93, which
// were folded into 91 and no longer exist as steps.
func TestLegacyLedgerCarriesOverAppliedSet(t *testing.T) {
	db := openLedgerTestDB(t)

	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatalf("create legacy ledger: %v", err)
	}
	for v := 1; v <= 93; v++ {
		if _, err := db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, 0)`, v); err != nil {
			t.Fatalf("seed version %d: %v", v, err)
		}
	}

	if err := createMigrationsTable(db); err != nil {
		t.Fatalf("createMigrationsTable: %v", err)
	}

	applied, err := appliedSteps(db)
	if err != nil {
		t.Fatalf("appliedSteps: %v", err)
	}

	want := 0
	for _, m := range migrations {
		if m.Version <= 93 {
			want++
		}
	}
	if len(applied) != want {
		t.Fatalf("carried over %d steps, want %d", len(applied), want)
	}
	if !applied["add_slack_notifications"] {
		t.Error("add_slack_notifications (91) must count as applied on a v93 ledger")
	}
	if applied["add_notifications_read_at"] {
		t.Error("add_notifications_read_at (94) must not be marked applied by a v93 ledger")
	}
	if applied["create_push_subscriptions"] {
		t.Error("create_push_subscriptions (95) must not be marked applied by a v93 ledger")
	}
}

// TestStepIDsAreUnique guards the ledger key. A duplicate ID would silently skip
// the second step, leaving its table missing on every new database.
func TestStepIDsAreUnique(t *testing.T) {
	seen := make(map[string]bool, len(migrations))
	for _, m := range migrations {
		if seen[m.Name] {
			t.Fatalf("duplicate migration step ID %q", m.Name)
		}
		seen[m.Name] = true
	}
}
