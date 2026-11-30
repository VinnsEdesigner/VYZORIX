// SPDX-License-Identifier: Apache-2.0
// schema group: devices (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_devices_device_group_devices(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_group_devices (
			group_id   TEXT NOT NULL,
			device_id  TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			PRIMARY KEY (group_id, device_id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_dgd_device ON device_group_devices(device_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_dgd_group ON device_group_devices(group_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_devices_device_group_members(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_group_members (
			group_id     TEXT NOT NULL,
			user_id  TEXT NOT NULL,
			created_at   DATETIME NOT NULL,
			PRIMARY KEY (group_id, user_id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_dgm_group ON device_group_members(group_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_dgm_operator ON device_group_members(user_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_devices_device_groups(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_groups (
			id         TEXT PRIMARY KEY,
			org_id     TEXT NOT NULL,
			name       TEXT NOT NULL,
			created_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_groups_org ON device_groups(org_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_devices_device_logs(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_logs (
			id              TEXT PRIMARY KEY,
			device_id       TEXT NOT NULL,
			event_type      TEXT NOT NULL,
			timestamp       INTEGER NOT NULL,
			data            TEXT
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_logs_cursor
		ON device_logs(device_id, timestamp DESC, id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_logs_device_timestamp 
		ON device_logs(device_id, timestamp DESC, id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_logs_event_type 
		ON device_logs(event_type)`); err != nil {
		return err
	}
	return nil
}

func migrate_devices_device_settings(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS "device_settings" (
			id TEXT PRIMARY KEY,
			device_imei TEXT NOT NULL UNIQUE,
			custom_name TEXT,
			location TEXT,
			metadata JSONB,
			thresholds JSONB,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY (device_imei) REFERENCES devices(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_settings_imei ON device_settings(device_imei)`); err != nil {
		return err
	}
	return nil
}

func migrate_devices_devices(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS devices (
			id TEXT PRIMARY KEY,
			firebase_install_id TEXT NOT NULL,
			fcm_token TEXT,
			app_version TEXT,
			device_class TEXT,
			online INTEGER NOT NULL DEFAULT 0,
			registered_at INTEGER NOT NULL,
			last_seen INTEGER NOT NULL,
			user_id TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		, device_name TEXT, manufacturer TEXT, os_version TEXT, security_patch TEXT, build_id TEXT, deregistered_at INTEGER, deletion_scheduled_at INTEGER, fcm_token_refreshed_at INTEGER, organization_id TEXT, model TEXT, tags TEXT DEFAULT '[]', tier INTEGER NOT NULL DEFAULT 1, public_key TEXT, pairing_code TEXT, pairing_expires_at INTEGER, api_level INTEGER NOT NULL DEFAULT 0, supported_abis TEXT, ram_bytes INTEGER NOT NULL DEFAULT 0, storage_bytes INTEGER NOT NULL DEFAULT 0, secret_public_key TEXT, reported_config_version INTEGER, reported_app_digests TEXT, reported_at INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_devices_pairing_code ON devices(pairing_code)`); err != nil {
		return err
	}
	return nil
}

var groupDevices = Group{
	Name: "devices",
	Steps: []Step{
		{ID: "schema_create_device_group_devices", Seq: 200, Apply: migrate_devices_device_group_devices},
		{ID: "schema_create_device_group_members", Seq: 200, Apply: migrate_devices_device_group_members},
		{ID: "schema_create_device_groups", Seq: 200, Apply: migrate_devices_device_groups},
		{ID: "schema_create_device_logs", Seq: 200, Apply: migrate_devices_device_logs},
		{ID: "schema_create_device_settings", Seq: 200, Apply: migrate_devices_device_settings},
		{ID: "schema_create_devices", Seq: 200, Apply: migrate_devices_devices},
	},
}
