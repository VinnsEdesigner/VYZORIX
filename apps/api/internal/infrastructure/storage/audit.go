// SPDX-License-Identifier: Apache-2.0
// schema group: audit (reconstructed from the live Turso schema)

package storage

import (
	"context"
	"database/sql"
)

func migrate_audit_audit_logs(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS audit_logs (
			id TEXT PRIMARY KEY,
			user_id TEXT,
			action TEXT NOT NULL,
			details TEXT,
			ip_address TEXT,
			user_agent TEXT,
			created_at INTEGER NOT NULL
		, resource_type TEXT, resource_id TEXT, metadata TEXT, result TEXT, trace_id TEXT, risk_tier TEXT, actor_type TEXT, actor_email TEXT, old_value TEXT, new_value TEXT, org_id TEXT, message TEXT)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_org_created
             ON audit_logs(org_id, created_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_user_created
             ON audit_logs(user_id, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

func migrate_audit_registration_logs(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS registration_logs (
			id                  TEXT PRIMARY KEY,
			inbox_request_id    TEXT,
			device_id           TEXT,
			action              TEXT NOT NULL,
			old_status          TEXT,
			new_status          TEXT,
			performed_by        TEXT,
			reason              TEXT,
			created_at          INTEGER NOT NULL, client_ip TEXT, user_agent TEXT,
			FOREIGN KEY(inbox_request_id) REFERENCES inbox_requests(id) ON DELETE SET NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_registration_logs_device 
		ON registration_logs(device_id, created_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_registration_logs_request 
		ON registration_logs(inbox_request_id, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

var groupAudit = Group{
	Name: "audit",
	Steps: []Step{
		{ID: "schema_create_audit_logs", Seq: 200, Apply: migrate_audit_audit_logs},
		{ID: "schema_create_registration_logs", Seq: 200, Apply: migrate_audit_registration_logs},
		{ID: "audit_log_message_backfill", Apply: migrateAuditLogMessage},
	},
}

// migrateAuditLogMessage adds the human-readable sentence an audit entry carries and
// backfills it from the older `details` column that used to hold the same text. The
// action stays the machine identifier; message is what a person reads.
func migrateAuditLogMessage(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `ALTER TABLE audit_logs ADD COLUMN message TEXT`); err != nil {
		if !isDuplicateColumnErr(err) {
			return err
		}
	}

	_, err := tx.ExecContext(ctx, `UPDATE audit_logs SET message = details WHERE message IS NULL AND details IS NOT NULL`)

	return err
}
