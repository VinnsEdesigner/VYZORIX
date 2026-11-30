// SPDX-License-Identifier: Apache-2.0
// schema group: inbox (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_inbox_inbox_requests(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS inbox_requests (
			id                      TEXT PRIMARY KEY,
			device_imei             TEXT NOT NULL,
			firebase_install_id      TEXT NOT NULL,
			fcm_token               TEXT,
			device_name             TEXT,
			manufacturer            TEXT,
			os_version              TEXT,
			app_version             TEXT,
			device_class            TEXT,
			device_model            TEXT,
			status                  TEXT NOT NULL DEFAULT 'pending',
			reviewed_by             TEXT,
			reviewed_at             INTEGER,
			reviewed_reason         TEXT,
			rejection_reason        TEXT,
			command_secret          TEXT,
			created_at              INTEGER NOT NULL,
			updated_at              INTEGER NOT NULL
		, organization_id TEXT, confirmed_at INTEGER)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_inbox_imei 
		ON inbox_requests(device_imei)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_inbox_imei_unique 
			ON inbox_requests(device_imei)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_inbox_organization 
		ON inbox_requests(organization_id, status, created_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_inbox_status 
		ON inbox_requests(status, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

var groupInbox = Group{
	Name: "inbox",
	Steps: []Step{
		{ID: "schema_create_inbox_requests", Seq: 200, Apply: migrate_inbox_inbox_requests},
	},
}
