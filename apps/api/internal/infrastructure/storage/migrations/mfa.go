package migrations

import (
	"context"
	"database/sql"
)

func migrateUsersMFALastVerified(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "users", "mfa_last_verified_at",
		`ALTER TABLE users ADD COLUMN mfa_last_verified_at INTEGER`)
}

func migrateCreateMFAEnrollments(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS mfa_enrollments (
			id                TEXT PRIMARY KEY,
			user_id           TEXT NOT NULL UNIQUE,
			secret_ciphertext TEXT NOT NULL,
			secret_mac        TEXT NOT NULL,
			expires_at        INTEGER NOT NULL,
			attempts          INTEGER NOT NULL DEFAULT 0,
			created_at        INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_mfa_enrollments_expiry ON mfa_enrollments(expires_at)`)
	return err
}

func migrateCreateMFAChallenges(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS mfa_challenges (
			id          TEXT PRIMARY KEY,
			user_id     TEXT NOT NULL,
			token_hash  TEXT NOT NULL UNIQUE,
			expires_at  INTEGER NOT NULL,
			consumed_at INTEGER,
			attempts    INTEGER NOT NULL DEFAULT 0,
			created_at  INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}

	for _, q := range []string{
		`CREATE INDEX IF NOT EXISTS idx_mfa_challenges_user ON mfa_challenges(user_id, expires_at)`,
		`CREATE INDEX IF NOT EXISTS idx_mfa_challenges_expiry ON mfa_challenges(expires_at)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}

	return nil
}

var groupMFA = Group{
	Name: "mfa",
	Steps: []Step{
		{ID: "users_mfa_last_verified", Apply: migrateUsersMFALastVerified},
		{ID: "create_mfa_enrollments", Apply: migrateCreateMFAEnrollments},
		{ID: "create_mfa_challenges", Apply: migrateCreateMFAChallenges},
	},
}
