package storage

import (
	"context"
	"database/sql"
)

// migrateAuditOrgScope makes audit rows attributable to an organisation. Rows
// written before this migration have no org_id and are never returned by an
// org-scoped audit query.
func migrateAuditOrgScope(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `ALTER TABLE audit_logs ADD COLUMN org_id TEXT`); err != nil {
		if !isDuplicateColumnErr(err) {
			return err
		}
	}

	_, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_audit_org_created
		ON audit_logs(org_id, created_at DESC)
	`)
	return err
}
