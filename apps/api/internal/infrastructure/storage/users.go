// SPDX-License-Identifier: Apache-2.0
// schema group: users (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_users_pending_fcm(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS pending_fcm (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			dispatch_id     TEXT NOT NULL,
			device_id       TEXT NOT NULL,
			token           TEXT NOT NULL,
			command         TEXT NOT NULL,
			priority        TEXT NOT NULL DEFAULT 'high',
			retry_count     INTEGER NOT NULL DEFAULT 0,
			next_retry_at   INTEGER NOT NULL,
			last_error      TEXT,
			created_at     INTEGER NOT NULL,
			updated_at     INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_pending_fcm_dispatch
		ON pending_fcm(dispatch_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_pending_fcm_next_retry
		ON pending_fcm(next_retry_at)`); err != nil {
		return err
	}
	return nil
}

func migrate_users_users(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS "users" (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			password_hash TEXT,
			
			mfa_secret TEXT,
			mfa_secret_mac TEXT,
			mfa_enabled INTEGER NOT NULL DEFAULT 0,
			backup_codes TEXT,
			email_verified INTEGER NOT NULL DEFAULT 0,
			google_id TEXT,
			github_id TEXT,
			thresholds TEXT,
			client_settings TEXT,
			last_organization_id TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		, fcm_token TEXT, mfa_enabled_at INTEGER, instance_role TEXT NOT NULL DEFAULT 'none', avatar_url TEXT NOT NULL DEFAULT '', last_login_at INTEGER, disabled_at INTEGER, mfa_last_verified_at INTEGER)`); err != nil {
		return err
	}
	return nil
}

var groupUsers = Group{
	Name: "users",
	Steps: []Step{
		{ID: "schema_create_pending_fcm", Seq: 200, Apply: migrate_users_pending_fcm},
		{ID: "schema_create_users", Seq: 200, Apply: migrate_users_users},
	},
}
