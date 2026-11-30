// SPDX-License-Identifier: Apache-2.0
// schema group: settings (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_settings_settings(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	return nil
}

func migrate_settings_user_settings(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS "user_settings" (
			user_id              TEXT PRIMARY KEY,
			server_url               TEXT,
			device_id                TEXT,
			request_timeout_ms        INTEGER NOT NULL DEFAULT 8000,
			auto_reconnect           INTEGER NOT NULL DEFAULT 1,
			strict_hmac              INTEGER NOT NULL DEFAULT 0,
			log_buffer_limit         INTEGER NOT NULL DEFAULT 500,
			signal_history_limit     INTEGER NOT NULL DEFAULT 240,
			risk_warn                INTEGER NOT NULL DEFAULT 70,
			risk_crit                INTEGER NOT NULL DEFAULT 85,
			thermal_warn             INTEGER NOT NULL DEFAULT 45,
			thermal_crit             INTEGER NOT NULL DEFAULT 50,
			buffer_warn              INTEGER NOT NULL DEFAULT 30,
			buffer_crit              INTEGER NOT NULL DEFAULT 15,
			notifications_enabled    INTEGER NOT NULL DEFAULT 1,
			notify_email             TEXT,
			notify_push              INTEGER NOT NULL DEFAULT 1,
			notify_webhook           INTEGER NOT NULL DEFAULT 0,
			webhook_url              TEXT,
			webhook_secret           TEXT,
			webhook_types            TEXT,
			notify_threshold_breach  INTEGER NOT NULL DEFAULT 1,
			notify_device_offline    INTEGER NOT NULL DEFAULT 1,
			notify_device_online     INTEGER NOT NULL DEFAULT 1,
			notify_update_available   INTEGER NOT NULL DEFAULT 1,
			notify_command_failed     INTEGER NOT NULL DEFAULT 1,
			notify_registration_request INTEGER NOT NULL DEFAULT 1,
			created_at               INTEGER NOT NULL,
			updated_at               INTEGER NOT NULL, preferences TEXT DEFAULT '{}', notify_email_address TEXT, notify_slack INTEGER NOT NULL DEFAULT 0, slack_enabled INTEGER NOT NULL DEFAULT 0, slack_team_id TEXT, slack_team_name TEXT, slack_user_id TEXT, slack_access_token TEXT, slack_channel_id TEXT, slack_channel_name TEXT, notifications_read_at INTEGER,
			FOREIGN KEY(user_id) REFERENCES "users"(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	return nil
}

var groupSettings = Group{
	Name: "settings",
	Steps: []Step{
		{ID: "schema_create_settings", Seq: 200, Apply: migrate_settings_settings},
		{ID: "schema_create_user_settings", Seq: 200, Apply: migrate_settings_user_settings},
	},
}
