// SPDX-License-Identifier: Apache-2.0
// schema group: events (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_events_events(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS events (
			id              TEXT PRIMARY KEY,
			event_type      TEXT NOT NULL,
			device_id       TEXT,
			user_id     TEXT,
			payload         TEXT,
			created_at      INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_events_device_id 
		ON events(device_id, created_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_events_operator_id 
		ON events(user_id, created_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_events_type 
		ON events(event_type, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

var groupEvents = Group{
	Name: "events",
	Steps: []Step{
		{ID: "schema_create_events", Seq: 200, Apply: migrate_events_events},
	},
}
