// SPDX-License-Identifier: Apache-2.0
// schema group: email (reconstructed from the live Turso schema)

package migrations

import "database/sql"

func migrate_email_email_verifications(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS email_verifications (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL, email_sent_at INTEGER, email_error TEXT DEFAULT '',
			FOREIGN KEY(user_id) REFERENCES "users"(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	return nil
}

var groupEmail = Group{
	Name: "email",
	Steps: []Step{
		{ID: "create_email_verifications", Apply: migrate_email_email_verifications},
	},
}
