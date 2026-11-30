// SPDX-License-Identifier: Apache-2.0
// schema group: password_reset (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_password_reset_password_reset_resend_tracker(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS password_reset_resend_tracker (
			id TEXT PRIMARY KEY,
			email_hash TEXT NOT NULL UNIQUE,
			resend_count INTEGER NOT NULL DEFAULT 1,
			last_resend_at INTEGER NOT NULL,
			lockout_until INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	return nil
}

func migrate_password_reset_password_reset_tokens(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS password_reset_tokens (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			expires_at INTEGER NOT NULL,
			used_at INTEGER,
			created_at INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES "users"(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	return nil
}

var groupPasswordReset = Group{
	Name: "password_reset",
	Steps: []Step{
		{ID: "schema_create_password_reset_resend_tracker", Seq: 200, Apply: migrate_password_reset_password_reset_resend_tracker},
		{ID: "schema_create_password_reset_tokens", Seq: 200, Apply: migrate_password_reset_password_reset_tokens},
	},
}
