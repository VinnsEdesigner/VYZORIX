// SPDX-License-Identifier: Apache-2.0
// schema group: oauth (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_oauth_oauth_states(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS oauth_states (
			id TEXT PRIMARY KEY,
			state TEXT NOT NULL,
			redirect_url TEXT NOT NULL,
			provider TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		, user_id TEXT)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_oauth_states_expires 
		ON oauth_states(expires_at)`); err != nil {
		return err
	}
	return nil
}

var groupOAuth = Group{
	Name: "oauth",
	Steps: []Step{
		{ID: "schema_create_oauth_states", Seq: 200, Apply: migrate_oauth_oauth_states},
	},
}
