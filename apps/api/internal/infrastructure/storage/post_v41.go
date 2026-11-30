// SPDX-License-Identifier: Apache-2.0
// schema group: post_v41 (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_post_v41_frontier(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS frontier ( run_id TEXT NOT NULL, url TEXT NOT NULL, depth INTEGER NOT NULL, claimed_at TEXT, PRIMARY KEY (run_id, url))`); err != nil {
		return err
	}
	return nil
}

func migrate_post_v41_instance_grants(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS instance_grants (
			id           TEXT PRIMARY KEY,
			user_id      TEXT NOT NULL,
			role         TEXT NOT NULL CHECK (role IN ('instance_admin', 'instance_viewer')),
			granted_by   TEXT,
			granted_at   INTEGER NOT NULL,
			expires_at   INTEGER,
			reason       TEXT,
			source       TEXT NOT NULL CHECK (source IN ('bootstrap', 'api', 'cli', 'jit')),
			revoked_at   INTEGER,
			revoked_by   TEXT,
			UNIQUE (user_id, role, granted_at)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_instance_grants_expiry
			ON instance_grants(expires_at)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_instance_grants_user
			ON instance_grants(user_id, revoked_at, expires_at)`); err != nil {
		return err
	}
	return nil
}

func migrate_post_v41_server_locks(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS server_locks (name TEXT PRIMARY KEY, holder TEXT NOT NULL, acquired_at INTEGER NOT NULL, expires_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	return nil
}

func migrate_post_v41_visited(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS visited ( run_id TEXT NOT NULL, url TEXT NOT NULL, PRIMARY KEY (run_id, url))`); err != nil {
		return err
	}
	return nil
}

var groupPostV41 = Group{
	Name: "post_v41",
	Steps: []Step{
		{ID: "schema_create_frontier", Seq: 200, Apply: migrate_post_v41_frontier},
		{ID: "schema_create_instance_grants", Seq: 200, Apply: migrate_post_v41_instance_grants},
		{ID: "schema_create_server_locks", Seq: 200, Apply: migrate_post_v41_server_locks},
		{ID: "schema_create_visited", Seq: 200, Apply: migrate_post_v41_visited},
	},
}
