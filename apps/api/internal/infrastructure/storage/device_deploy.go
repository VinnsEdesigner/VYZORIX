// SPDX-License-Identifier: Apache-2.0
// schema group: device_deploy (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_device_deploy_config_versions(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS config_versions (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			resource_type TEXT NOT NULL,
			version INTEGER NOT NULL,
			snapshot TEXT NOT NULL,
			changed_by TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			UNIQUE(org_id, resource_type, version)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_config_versions_lookup ON config_versions(org_id, resource_type, version DESC)`); err != nil {
		return err
	}
	return nil
}

func migrate_device_deploy_device_app_secrets(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_app_secrets (
			device_id  TEXT NOT NULL,
			app        TEXT NOT NULL,
			key        TEXT NOT NULL,
			ciphertext TEXT NOT NULL,
			generation INTEGER NOT NULL DEFAULT 1,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (device_id, app, key)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_app_secrets_device_app ON device_app_secrets (device_id, app)`); err != nil {
		return err
	}
	return nil
}

func migrate_device_deploy_device_deploy_configs(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_deploy_configs (
			device_id  TEXT NOT NULL,
			kind       TEXT NOT NULL,
			version    INTEGER NOT NULL,
			document   TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			applied_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (device_id, kind)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_deploy_configs_device ON device_deploy_configs (device_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_device_deploy_device_deploy_credentials(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS device_deploy_credentials (
			id          TEXT NOT NULL PRIMARY KEY,
			org_id      TEXT NOT NULL,
			device_id   TEXT NOT NULL,
			name        TEXT NOT NULL,
			prefix      TEXT NOT NULL,
			token_hash  TEXT NOT NULL UNIQUE,
			created_by  TEXT NOT NULL,
			created_at  INTEGER NOT NULL,
			last_used_at INTEGER,
			revoked_at  INTEGER
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_deploy_credentials_device ON device_deploy_credentials (device_id)`); err != nil {
		return err
	}
	return nil
}

var groupDeviceDeploy = Group{
	Name: "device_deploy",
	Steps: []Step{
		{ID: "schema_create_config_versions", Seq: 200, Apply: migrate_device_deploy_config_versions},
		{ID: "schema_create_device_app_secrets", Seq: 200, Apply: migrate_device_deploy_device_app_secrets},
		{ID: "schema_create_device_deploy_configs", Seq: 200, Apply: migrate_device_deploy_device_deploy_configs},
		{ID: "schema_create_device_deploy_credentials", Seq: 200, Apply: migrate_device_deploy_device_deploy_credentials},
	},
}
