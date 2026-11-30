package storage

import (
	"context"
	"database/sql"
)

// migratePermissionElevations creates the store for time-boxed permission grants.
//
// A durable assignment lives in resource_permissions; an elevation is a loan that lapses
// on its own, so it is a separate row with an expiry, a grantor and a reason. The two
// stores are read together (ListEffective) and never merged on write, so a loan can never
// overwrite a durable grant on the same scope.
func migratePermissionElevations(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS permission_elevations (
		id          TEXT PRIMARY KEY,
		org_id      TEXT NOT NULL,
		user_id     TEXT NOT NULL,
		action      TEXT NOT NULL,
		scope       TEXT NOT NULL,
		granted_by  TEXT NOT NULL,
		granted_at  INTEGER NOT NULL,
		expires_at  INTEGER NOT NULL,
		reason      TEXT,
		revoked_at  INTEGER,
		revoked_by  TEXT
	)`); err != nil {
		return err
	}

	for _, q := range []string{
		// The effective read is "live rows for this user in this org".
		`CREATE INDEX IF NOT EXISTS idx_permission_elevations_user
			ON permission_elevations(user_id, org_id, revoked_at, expires_at)`,
		// The admin listing is per org, newest first.
		`CREATE INDEX IF NOT EXISTS idx_permission_elevations_org
			ON permission_elevations(org_id, granted_at DESC)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}

	return nil
}
