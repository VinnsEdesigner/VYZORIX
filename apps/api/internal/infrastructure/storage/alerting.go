// SPDX-License-Identifier: Apache-2.0
// schema group: alerting (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_alerting_alert_events(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS alert_events (
			id TEXT PRIMARY KEY,
			rule_id TEXT NOT NULL,
			from_state TEXT NOT NULL,
			to_state TEXT NOT NULL,
			value REAL NOT NULL,
			created_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_alert_events_rule ON alert_events(rule_id, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

func migrate_alerting_alert_instances(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS "alert_instances" (
			rule_id TEXT NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
			labels_hash TEXT NOT NULL DEFAULT '',
			labels TEXT NOT NULL DEFAULT '{}',
			state TEXT NOT NULL DEFAULT 'inactive',
			since INTEGER NOT NULL DEFAULT 0,
			last_evaluated INTEGER NOT NULL DEFAULT 0,
			last_value REAL NOT NULL DEFAULT 0,
			last_notified_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (rule_id, labels_hash)
		)`); err != nil {
		return err
	}
	return nil
}

func migrate_alerting_alert_rules(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS alert_rules (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			metric TEXT NOT NULL,
			condition TEXT NOT NULL,
			threshold REAL NOT NULL,
			for_seconds INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			webhook_url TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		, notify_interval_seconds INTEGER NOT NULL DEFAULT 0, on_no_data TEXT NOT NULL DEFAULT '', on_error TEXT NOT NULL DEFAULT '')`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_alert_rules_org ON alert_rules(org_id)`); err != nil {
		return err
	}
	return nil
}

var groupAlerting = Group{
	Name: "alerting",
	Steps: []Step{
		{ID: "schema_create_alert_events", Seq: 200, Apply: migrate_alerting_alert_events},
		{ID: "schema_create_alert_instances", Seq: 200, Apply: migrate_alerting_alert_instances},
		{ID: "schema_create_alert_rules", Seq: 200, Apply: migrate_alerting_alert_rules},
	},
}
