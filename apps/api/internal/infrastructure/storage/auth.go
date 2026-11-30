// SPDX-License-Identifier: Apache-2.0
// schema group: auth (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_auth_auth_sessions(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS auth_sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			organization_id TEXT,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			user_agent TEXT,
			ip_address TEXT, mfa_verified_at INTEGER, signing_key TEXT,
			FOREIGN KEY(user_id) REFERENCES "users"(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	return nil
}

func migrate_auth_refresh_tokens(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS refresh_tokens (
			id              TEXT PRIMARY KEY,
			token_hash      TEXT NOT NULL UNIQUE,
			user_id     TEXT NOT NULL,
			session_id      TEXT NOT NULL,
			expires_at      INTEGER NOT NULL,
			created_at      INTEGER NOT NULL,
			replaced_by_id  TEXT,
			is_revoked      INTEGER NOT NULL DEFAULT 0,
			revoked_at      INTEGER,
			FOREIGN KEY(user_id) REFERENCES "users"(id) ON DELETE CASCADE,
			FOREIGN KEY(session_id) REFERENCES auth_sessions(id) ON DELETE CASCADE,
			FOREIGN KEY(replaced_by_id) REFERENCES refresh_tokens(id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_operator_id 
		ON refresh_tokens(user_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_session_id 
		ON refresh_tokens(session_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_token_hash 
		ON refresh_tokens(token_hash)`); err != nil {
		return err
	}
	return nil
}

func migrate_auth_session_revocations(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS session_revocations (
			session_id TEXT PRIMARY KEY,
			revoked_at INTEGER NOT NULL,
			reason TEXT
		)`); err != nil {
		return err
	}
	return nil
}

var groupAuth = Group{
	Name: "auth",
	Steps: []Step{
		{ID: "schema_create_auth_sessions", Seq: 200, Apply: migrate_auth_auth_sessions},
		{ID: "schema_create_refresh_tokens", Seq: 200, Apply: migrate_auth_refresh_tokens},
		{ID: "schema_create_session_revocations", Seq: 200, Apply: migrate_auth_session_revocations},
	},
}
