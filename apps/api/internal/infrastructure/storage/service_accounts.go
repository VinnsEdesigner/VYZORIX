// SPDX-License-Identifier: Apache-2.0
// schema group: service_accounts (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_service_accounts_service_account_tokens(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS service_account_tokens (
			id TEXT PRIMARY KEY,
			service_id TEXT NOT NULL,
			name TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			key_prefix TEXT NOT NULL,
			scopes TEXT NOT NULL DEFAULT '[]',
			valid INTEGER NOT NULL DEFAULT 1,
			expires_at INTEGER,
			revoked_at INTEGER,
			created_at INTEGER NOT NULL
		, last_used_at INTEGER, basic_role TEXT, roles TEXT)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_service_account_tokens_service ON service_account_tokens(service_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_service_account_tokens_service_name
		 ON service_account_tokens(service_id, name)`); err != nil {
		return err
	}
	return nil
}

func migrate_service_accounts_service_accounts(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS service_accounts (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		, disabled_at INTEGER, disabled_by TEXT, enabled_by TEXT, disabled_reason TEXT)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_service_accounts_org ON service_accounts(org_id)`); err != nil {
		return err
	}
	return nil
}

var groupServiceAccounts = Group{
	Name: "service_accounts",
	Steps: []Step{
		{ID: "schema_create_service_account_tokens", Seq: 200, Apply: migrate_service_accounts_service_account_tokens},
		{ID: "schema_create_service_accounts", Seq: 200, Apply: migrate_service_accounts_service_accounts},
	},
}
