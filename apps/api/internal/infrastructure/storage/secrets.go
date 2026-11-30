// SPDX-License-Identifier: Apache-2.0
// schema group: secrets (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_secrets_secret_backup(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS secret_backup (
        name       TEXT PRIMARY KEY,
        value_b64  TEXT NOT NULL,
        note       TEXT NOT NULL DEFAULT '',
        updated_at INTEGER NOT NULL
     )`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_secret_backup_updated ON secret_backup (updated_at)`); err != nil {
		return err
	}
	return nil
}

func migrate_secrets_signing_keys(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS signing_keys (
			id TEXT PRIMARY KEY,
			client_id TEXT NOT NULL,
			key_hash TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			expires_at INTEGER,
			FOREIGN KEY(client_id) REFERENCES api_clients(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	return nil
}

var groupSecrets = Group{
	Name: "secrets",
	Steps: []Step{
		{ID: "schema_create_secret_backup", Seq: 200, Apply: migrate_secrets_secret_backup},
		{ID: "schema_create_signing_keys", Seq: 200, Apply: migrate_secrets_signing_keys},
	},
}
