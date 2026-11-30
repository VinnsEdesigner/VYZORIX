// SPDX-License-Identifier: Apache-2.0
// schema group: api_keys (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_api_keys_api_clients(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS api_clients (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL,
			platform TEXT NOT NULL DEFAULT 'web',
			client_secret_hash TEXT NOT NULL,
			hmac_key TEXT,
			allowed_origins TEXT,
			allowed_paths TEXT,
			rate_limit INTEGER NOT NULL DEFAULT 0,
			is_active INTEGER NOT NULL DEFAULT 1,
			request_count INTEGER NOT NULL DEFAULT 0,
			last_request_at INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES "users"(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_api_clients_is_active ON api_clients(is_active)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_api_clients_operator_id ON api_clients(user_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_api_keys_api_keys(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS api_keys (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL,
			key_prefix TEXT NOT NULL,
			key_hash TEXT NOT NULL,
			signing_secret TEXT NOT NULL DEFAULT '',
			scope TEXT NOT NULL DEFAULT 'read',
			expires_at INTEGER,
			is_active INTEGER NOT NULL DEFAULT 1,
			request_count INTEGER NOT NULL DEFAULT 0,
			last_request_at INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			revoked_at INTEGER,
			organization_id TEXT,
			FOREIGN KEY(user_id) REFERENCES "users"(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_api_keys_created_at ON api_keys(created_at)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_api_keys_is_active ON api_keys(is_active)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_api_keys_key_hash ON api_keys(key_hash)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_api_keys_operator_id ON api_keys(user_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_api_keys_org ON api_keys(organization_id)`); err != nil {
		return err
	}
	return nil
}

var groupAPIKeys = Group{
	Name: "api_keys",
	Steps: []Step{
		{ID: "schema_create_api_clients", Seq: 200, Apply: migrate_api_keys_api_clients},
		{ID: "schema_create_api_keys", Seq: 200, Apply: migrate_api_keys_api_keys},
	},
}
