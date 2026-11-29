package storage

import (
	"context"
	"database/sql"
	"strings"
)

// migrateAuditLogOrgAttribution adds the organisation an audit entry belongs to.
//
// The column is nullable on purpose. Rows written before it existed have no org, and
// guessing one would attribute another tenant's action to this one. An unattributed row is
// therefore shown only in its actor's personal log, never in an organisation scope.
func migrateAuditLogOrgAttribution(tx *sql.Tx) error {
	ctx := context.Background()

	for _, stmt := range []string{
		`ALTER TABLE audit_logs ADD COLUMN org_id TEXT`,
		// The org scope lists by org newest-first, so the index carries the sort column.
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_org_created
             ON audit_logs(org_id, created_at DESC)`,
		// The personal scope lists one actor's entries newest-first.
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_user_created
             ON audit_logs(user_id, created_at DESC)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil &&
			!strings.Contains(err.Error(), "duplicate column") &&
			!strings.Contains(err.Error(), "already exists") {
			return err
		}
	}

	return nil
}
