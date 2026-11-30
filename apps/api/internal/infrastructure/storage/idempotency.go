// SPDX-License-Identifier: Apache-2.0
// schema group: idempotency (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_idempotency_idempotency_records(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS idempotency_records (
		id TEXT PRIMARY KEY,
		method TEXT NOT NULL,
		path TEXT NOT NULL,
		hash TEXT NOT NULL,
		status_code INTEGER NOT NULL,
		response_body BLOB NOT NULL,
		created_at DATETIME NOT NULL,
		expires_at DATETIME NOT NULL,
		content_type TEXT NOT NULL,
		client_ip TEXT,
		user_agent TEXT
	, organization_id TEXT)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_idempotency_expires_at ON idempotency_records(expires_at)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_idempotency_method_path ON idempotency_records(method, path)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_idempotency_records_org
             ON idempotency_records(organization_id, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

var groupIdempotency = Group{
	Name: "idempotency",
	Steps: []Step{
		{ID: "schema_create_idempotency_records", Seq: 200, Apply: migrate_idempotency_idempotency_records},
	},
}
