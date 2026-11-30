// SPDX-License-Identifier: Apache-2.0
// schema group: message_queue (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_message_queue_message_queue(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS message_queue (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL,
			frame_json TEXT NOT NULL,
			enqueued_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_message_queue_device_expires 
		ON message_queue(device_id, expires_at)`); err != nil {
		return err
	}
	return nil
}

var groupMessageQueue = Group{
	Name: "message_queue",
	Steps: []Step{
		{ID: "schema_create_message_queue", Seq: 200, Apply: migrate_message_queue_message_queue},
	},
}
