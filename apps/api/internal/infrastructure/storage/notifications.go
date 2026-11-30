// SPDX-License-Identifier: Apache-2.0
// schema group: notifications (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_notifications_contact_points(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS contact_points (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			channel TEXT NOT NULL,
			config TEXT NOT NULL DEFAULT '{}',
			secret TEXT NOT NULL DEFAULT '',
			template_id TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_contact_points_org ON contact_points(org_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_notifications_notification_audit_log(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS notification_audit_log (
			id              TEXT PRIMARY KEY,
			user_id     TEXT NOT NULL,
			event_type      TEXT NOT NULL,
			channel         TEXT NOT NULL,
			payload         TEXT,
			sent_at         INTEGER NOT NULL, device_id TEXT, success INTEGER NOT NULL DEFAULT 0, error_msg TEXT,
			FOREIGN KEY(user_id) REFERENCES "users"(id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_notification_audit_channel 
		ON notification_audit_log(channel, sent_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_notification_audit_operator 
		ON notification_audit_log(user_id, sent_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_notification_audit_type 
		ON notification_audit_log(event_type, sent_at DESC)`); err != nil {
		return err
	}
	return nil
}

func migrate_notifications_notification_deliveries(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS notification_deliveries (
			id TEXT PRIMARY KEY,
			contact_point_id TEXT NOT NULL,
			channel TEXT NOT NULL,
			status TEXT NOT NULL,
			error TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_notification_deliveries_cp ON notification_deliveries(contact_point_id, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

func migrate_notifications_push_subscriptions(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS push_subscriptions (
			endpoint   TEXT PRIMARY KEY,
			user_id    TEXT NOT NULL,
			p256dh     TEXT NOT NULL,
			auth       TEXT NOT NULL,
			user_agent TEXT,
			created_at INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user
		ON push_subscriptions(user_id)`); err != nil {
		return err
	}
	return nil
}

var groupNotifications = Group{
	Name: "notifications",
	Steps: []Step{
		{ID: "schema_create_contact_points", Seq: 200, Apply: migrate_notifications_contact_points},
		{ID: "schema_create_notification_audit_log", Seq: 200, Apply: migrate_notifications_notification_audit_log},
		{ID: "schema_create_notification_deliveries", Seq: 200, Apply: migrate_notifications_notification_deliveries},
		{ID: "schema_create_push_subscriptions", Seq: 200, Apply: migrate_notifications_push_subscriptions},
	},
}
