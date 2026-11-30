// SPDX-License-Identifier: Apache-2.0
// schema group: updates (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_updates_update_push_devices(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS update_push_devices (
			id              TEXT PRIMARY KEY,
			push_id         TEXT NOT NULL,
			device_id       TEXT NOT NULL,
			status          TEXT NOT NULL DEFAULT 'pending',
			sent_at         INTEGER,
			acknowledged_at INTEGER,
			error           TEXT,
			retry_count     INTEGER NOT NULL DEFAULT 0,
			created_at      INTEGER NOT NULL,
			updated_at      INTEGER NOT NULL,
			FOREIGN KEY(push_id) REFERENCES update_pushes(id) ON DELETE CASCADE,
			FOREIGN KEY(device_id) REFERENCES devices(id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_push_device 
		ON update_push_devices(push_id, device_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_push_devices_status 
		ON update_push_devices(status)`); err != nil {
		return err
	}
	return nil
}

func migrate_updates_update_pushes(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS update_pushes (
			id              TEXT PRIMARY KEY,
			version_id      TEXT NOT NULL,
			install_type    TEXT NOT NULL DEFAULT 'immediate',
			scheduled_at    INTEGER,
			status          TEXT NOT NULL DEFAULT 'pending',
			initiated_by   TEXT NOT NULL,
			initiated_at    INTEGER NOT NULL,
			completed_at    INTEGER,
			cancelled_at    INTEGER,
			cancelled_by    TEXT, organization_id TEXT,
			FOREIGN KEY(version_id) REFERENCES update_versions(id),
			FOREIGN KEY(initiated_by) REFERENCES "users"(id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_update_pushes_initiated_at 
		ON update_pushes(initiated_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_update_pushes_status 
		ON update_pushes(status)`); err != nil {
		return err
	}
	return nil
}

func migrate_updates_update_sync_status(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS update_sync_status (
			id                INTEGER PRIMARY KEY CHECK (id = 1),
			status            TEXT NOT NULL DEFAULT 'idle',
			last_sync_at      INTEGER,
			next_sync_at      INTEGER,
			last_error        TEXT,
			versions_found    INTEGER DEFAULT 0,
			syncing_since     INTEGER,
			created_at        INTEGER NOT NULL,
			updated_at        INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	return nil
}

func migrate_updates_update_versions(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS update_versions (
			id              TEXT PRIMARY KEY,
			version         TEXT NOT NULL UNIQUE,
			apk_filename    TEXT NOT NULL,
			apk_size        INTEGER NOT NULL,
			sha256          TEXT NOT NULL,
			release_date    INTEGER NOT NULL,
			release_notes   TEXT,
			release_type    TEXT NOT NULL DEFAULT 'minor',
			is_latest       INTEGER NOT NULL DEFAULT 0,
			created_at      INTEGER NOT NULL,
			updated_at      INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_versions_date 
		ON update_versions(release_date DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_versions_latest 
		ON update_versions(is_latest)`); err != nil {
		return err
	}
	return nil
}

var groupUpdates = Group{
	Name: "updates",
	Steps: []Step{
		{ID: "schema_create_update_push_devices", Seq: 200, Apply: migrate_updates_update_push_devices},
		{ID: "schema_create_update_pushes", Seq: 200, Apply: migrate_updates_update_pushes},
		{ID: "schema_create_update_sync_status", Seq: 200, Apply: migrate_updates_update_sync_status},
		{ID: "schema_create_update_versions", Seq: 200, Apply: migrate_updates_update_versions},
	},
}
