package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// openRetentionTestDB applies every migration, so the tables under test are the
// real ones rather than a hand-written fixture that could drift.
func openRetentionTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	for _, m := range migrations {
		applyTx(t, db, m)
	}

	return db
}

// TestRetentionDeletesAreScopedToOrganization is R3 at the SQL level: deleting
// one organisation's aged rows must leave the other organisation's rows alone.
func TestRetentionDeletesAreScopedToOrganization(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -100).UnixMilli()
	recent := time.Now().AddDate(0, 0, -1).UnixMilli()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	exec(`INSERT INTO users (id, email, password_hash, name, email_verified, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		"u-1", "u1@test.local", "h", "U1", 1, old, old)
	for _, org := range []string{"org-1", "org-2"} {
		exec(`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?,?,?,?,?)`,
			org, org, "u-1", old, old)
	}
	for _, d := range []struct{ id, org string }{{"dev-1", "org-1"}, {"dev-2", "org-2"}} {
		exec(`INSERT INTO devices (id, firebase_install_id, registered_at, last_seen, created_at, updated_at, organization_id)
		      VALUES (?,?,?,?,?,?,?)`, d.id, "fi-"+d.id, old, old, old, old, d.org)
		exec(`INSERT INTO telemetry (id, device_id, received_at) VALUES (?,?,?)`, "tel-old-"+d.id, d.id, old)
		exec(`INSERT INTO telemetry (id, device_id, received_at) VALUES (?,?,?)`, "tel-new-"+d.id, d.id, recent)
		exec(`INSERT INTO device_logs (id, device_id, event_type, timestamp) VALUES (?,?,?,?)`, "log-old-"+d.id, d.id, "event", old)
		exec(`INSERT INTO audit_logs (id, action, created_at, org_id) VALUES (?,?,?,?)`, "aud-old-"+d.org, "test", old, d.org)
		exec(`INSERT INTO audit_logs (id, action, created_at, org_id) VALUES (?,?,?,?)`, "aud-new-"+d.org, "test", recent, d.org)
	}

	repo := NewRetentionRepository(db)
	cutoff := time.Now().AddDate(0, 0, -30)

	if _, err := repo.DeleteTelemetryBefore(ctx, "org-1", cutoff); err != nil {
		t.Fatalf("delete telemetry: %v", err)
	}
	if _, err := repo.DeleteDeviceLogsBefore(ctx, "org-1", cutoff); err != nil {
		t.Fatalf("delete device logs: %v", err)
	}
	if _, err := repo.DeleteAuditLogsBefore(ctx, "org-1", cutoff); err != nil {
		t.Fatalf("delete audit: %v", err)
	}

	count := func(q string, args ...any) int {
		var n int
		if err := db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	// org-1's old rows are gone; its recent rows and all of org-2's remain.
	if n := count(`SELECT COUNT(*) FROM telemetry WHERE id = 'tel-old-dev-1'`); n != 0 {
		t.Error("org-1 old telemetry should have been deleted")
	}
	if n := count(`SELECT COUNT(*) FROM telemetry WHERE id = 'tel-new-dev-1'`); n != 1 {
		t.Error("org-1 recent telemetry must be kept")
	}
	if n := count(`SELECT COUNT(*) FROM telemetry WHERE id = 'tel-old-dev-2'`); n != 1 {
		t.Error("org-2 old telemetry must NOT be deleted by org-1's run")
	}
	if n := count(`SELECT COUNT(*) FROM device_logs WHERE id = 'log-old-dev-2'`); n != 1 {
		t.Error("org-2 old device logs must NOT be deleted by org-1's run")
	}
	if n := count(`SELECT COUNT(*) FROM audit_logs WHERE id = 'aud-old-org-2'`); n != 1 {
		t.Error("org-2 old audit rows must NOT be deleted by org-1's run")
	}
	if n := count(`SELECT COUNT(*) FROM audit_logs WHERE id = 'aud-old-org-1'`); n != 0 {
		t.Error("org-1 old audit rows should have been deleted")
	}
}

// TestRetentionLeavesUnattributedAuditRows proves the NULL-org rows written
// before attribution existed are not swept: guessing an owner could delete
// another tenant's trail.
func TestRetentionLeavesUnattributedAuditRows(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -100).UnixMilli()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO audit_logs (id, action, created_at) VALUES (?,?,?)`, "aud-null", "test", old); err != nil {
		t.Fatalf("seed: %v", err)
	}

	repo := NewRetentionRepository(db)
	if _, err := repo.DeleteAuditLogsBefore(ctx, "org-1", time.Now().AddDate(0, 0, -30)); err != nil {
		t.Fatalf("delete: %v", err)
	}

	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE id = 'aud-null'`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Error("a row with no organisation must not be deleted by any organisation's run")
	}
}
