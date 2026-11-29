package storage

import (
	"context"
	"database/sql"
	"strings"
)

// migrateIdempotencyOrgAttribution adds the organisation an idempotency record belongs to.
//
// The domain record already carried OrganizationID and the middleware set it, but the table
// had no column for it, so the value was silently dropped on write. The stored key is a hash
// of the tenant, so the row still replayed correctly — but nobody could answer "which
// organisation used this key", which is the first question when investigating a duplicate or
// a collision. Nullable, because a record written before this column (or by an unauthenticated
// request) has no org.
func migrateIdempotencyOrgAttribution(tx *sql.Tx) error {
	ctx := context.Background()

	for _, stmt := range []string{
		`ALTER TABLE idempotency_records ADD COLUMN organization_id TEXT`,
		`CREATE INDEX IF NOT EXISTS idx_idempotency_records_org
             ON idempotency_records(organization_id, created_at DESC)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil &&
			!strings.Contains(err.Error(), "duplicate column") &&
			!strings.Contains(err.Error(), "already exists") {
			return err
		}
	}

	return nil
}
