package storage

import (
	"context"
	"database/sql"
	"strings"
)

// migrateElevationDelegation adds the delegation flag to time-boxed grants. It defaults
// to 0, so every existing elevation stays non-delegable: being granted a permission is not
// the same as being allowed to pass it on.
func migrateElevationDelegation(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE permission_elevations ADD COLUMN delegable INTEGER NOT NULL DEFAULT 0`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		return err
	}

	return nil
}
