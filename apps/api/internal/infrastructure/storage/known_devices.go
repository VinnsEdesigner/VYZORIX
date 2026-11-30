// SPDX-License-Identifier: Apache-2.0
// schema group: known_devices (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_known_devices_known_device_signals(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS known_device_signals (
			user_id TEXT NOT NULL,
			fingerprint TEXT NOT NULL,
			kind        TEXT NOT NULL,
			value       TEXT NOT NULL,
			seen_at     INTEGER NOT NULL,
			PRIMARY KEY (user_id, fingerprint, kind, value)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_known_device_signals_operator_kind
			ON known_device_signals(user_id, fingerprint, kind, seen_at)`); err != nil {
		return err
	}
	return nil
}

func migrate_known_devices_known_devices(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS known_devices (
			user_id   TEXT NOT NULL,
			fingerprint   TEXT NOT NULL,
			first_seen_at INTEGER NOT NULL,
			last_seen_at  INTEGER NOT NULL,
			is_trusted    INTEGER NOT NULL DEFAULT 1,
			PRIMARY KEY (user_id, fingerprint)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_known_devices_operator_last_seen
			ON known_devices(user_id, last_seen_at)`); err != nil {
		return err
	}
	return nil
}

var groupKnownDevices = Group{
	Name: "known_devices",
	Steps: []Step{
		{ID: "schema_create_known_device_signals", Seq: 200, Apply: migrate_known_devices_known_device_signals},
		{ID: "schema_create_known_devices", Seq: 200, Apply: migrate_known_devices_known_devices},
	},
}
