// SPDX-License-Identifier: Apache-2.0
// schema group: device_events (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_device_events_device_events(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_events (
		id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
		device_id TEXT NOT NULL,
		event_type TEXT NOT NULL,
		timestamp TEXT NOT NULL DEFAULT (datetime('now')),
		data TEXT, severity TEXT DEFAULT 'info', source TEXT DEFAULT 'server', user_id TEXT,
		
		CONSTRAINT fk_device_events_device 
			FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
	)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_events_cursor 
		ON device_events(device_id, timestamp DESC, id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_events_device_timestamp 
		ON device_events(device_id, timestamp DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_events_severity
		ON device_events(device_id, severity, timestamp DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_events_source
		ON device_events(device_id, source, timestamp DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_device_events_type 
		ON device_events(device_id, event_type, timestamp DESC)`); err != nil {
		return err
	}
	return nil
}

var groupDeviceEvents = Group{
	Name: "device_events",
	Steps: []Step{
		{ID: "schema_create_device_events", Seq: 200, Apply: migrate_device_events_device_events},
	},
}
