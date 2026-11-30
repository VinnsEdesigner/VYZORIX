// SPDX-License-Identifier: Apache-2.0
// schema group: telemetry (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_telemetry_telemetry(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS telemetry (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL,
			received_at INTEGER NOT NULL,
			frame_data TEXT,
			risk_score INTEGER,
			buffer_level INTEGER,
			thermal_temp REAL,
			uptime INTEGER DEFAULT 0,
			FOREIGN KEY(device_id) REFERENCES devices(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_telemetry_device_time ON telemetry(device_id, received_at DESC)`); err != nil {
		return err
	}
	return nil
}

var groupTelemetry = Group{
	Name: "telemetry",
	Steps: []Step{
		{ID: "schema_create_telemetry", Seq: 200, Apply: migrate_telemetry_telemetry},
	},
}
