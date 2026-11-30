// SPDX-License-Identifier: Apache-2.0
// schema group: commands (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_commands_command_confirmations(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS command_confirmations (
		token       TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		org_id      TEXT,
		command     TEXT NOT NULL,
		device_id   TEXT,
		risk_tier   TEXT,
		created_at  DATETIME NOT NULL,
		expires_at  DATETIME NOT NULL,
		consumed_at DATETIME
	)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_command_confirmations_expires_at
	ON command_confirmations(expires_at)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_command_confirmations_operator
	ON command_confirmations(user_id, command)`); err != nil {
		return err
	}
	return nil
}

func migrate_commands_commands(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS commands (
			id TEXT PRIMARY KEY,
			dispatch_id TEXT NOT NULL UNIQUE,
			device_id TEXT NOT NULL,
			command TEXT NOT NULL,
			args TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			delivered_at INTEGER,
			completed_at INTEGER,
			status TEXT NOT NULL DEFAULT 'pending',
			failure_reason TEXT,
			wake_sent INTEGER NOT NULL DEFAULT 0, retry_count INTEGER NOT NULL DEFAULT 0, max_retries INTEGER NOT NULL DEFAULT 5, next_retry_at INTEGER, result TEXT,
			FOREIGN KEY(device_id) REFERENCES devices(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_commands_pending_retry
		ON commands(status, next_retry_at)
		WHERE status = 'pending'`); err != nil {
		return err
	}
	return nil
}

var groupCommands = Group{
	Name: "commands",
	Steps: []Step{
		{ID: "schema_create_command_confirmations", Seq: 200, Apply: migrate_commands_command_confirmations},
		{ID: "schema_create_commands", Seq: 200, Apply: migrate_commands_commands},
	},
}
