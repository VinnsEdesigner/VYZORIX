// SPDX-License-Identifier: Apache-2.0
// schema group: provisioning (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_provisioning_provisioning_connections(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS provisioning_connections (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			host TEXT NOT NULL DEFAULT '',
			token_ciphertext TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			last_error TEXT NOT NULL DEFAULT '',
			checked_at INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL, write_enabled INTEGER NOT NULL DEFAULT 0,
			UNIQUE(org_id, name),
			FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_connections_org
			ON provisioning_connections(org_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_provisioning_provisioning_events(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS provisioning_events (
                        id TEXT PRIMARY KEY,
                        org_id TEXT NOT NULL,
                        actor_kind TEXT NOT NULL,
                        actor_id TEXT NOT NULL,
                        actor_label TEXT NOT NULL DEFAULT '',
                        type TEXT NOT NULL,
                        resource_type TEXT NOT NULL,
                        resource_id TEXT NOT NULL DEFAULT '',
                        result TEXT NOT NULL,
                        detail TEXT NOT NULL DEFAULT '',
                        created_at INTEGER NOT NULL
                , dismissed_at INTEGER)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_events_org
                        ON provisioning_events(org_id, created_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_events_org_dismissed
		     ON provisioning_events(org_id, dismissed_at)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_events_resource
                        ON provisioning_events(org_id, resource_type, resource_id, created_at DESC)`); err != nil {
		return err
	}
	return nil
}

func migrate_provisioning_provisioning_job_results(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS provisioning_job_results (
			id TEXT PRIMARY KEY,
			job_id TEXT NOT NULL,
			resource_id TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL,
			outcome TEXT NOT NULL,
			message TEXT NOT NULL DEFAULT '',
			FOREIGN KEY (job_id) REFERENCES provisioning_jobs(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_job_results_job
			ON provisioning_job_results(job_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_provisioning_provisioning_jobs(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS provisioning_jobs (
			id TEXT PRIMARY KEY,
			repo_id TEXT NOT NULL,
			state TEXT NOT NULL,
			dry_run INTEGER NOT NULL DEFAULT 0,
			applied INTEGER NOT NULL DEFAULT 0,
			skipped INTEGER NOT NULL DEFAULT 0,
			failed INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			started_at INTEGER NOT NULL,
			finished_at INTEGER, duration_ms INTEGER NOT NULL DEFAULT 0,
			FOREIGN KEY (repo_id) REFERENCES provisioning_repositories(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_jobs_repo
			ON provisioning_jobs(repo_id, started_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_jobs_repo_state
                 ON provisioning_jobs(repo_id, state, started_at DESC)`); err != nil {
		return err
	}
	return nil
}

func migrate_provisioning_provisioning_repositories(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS provisioning_repositories (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			connection_id TEXT NOT NULL,
			name TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL,
			url TEXT NOT NULL,
			branch TEXT NOT NULL,
			path TEXT NOT NULL DEFAULT '/',
			sync_target TEXT NOT NULL DEFAULT 'device',
			sync_enabled INTEGER NOT NULL DEFAULT 1,
			sync_interval_seconds INTEGER NOT NULL DEFAULT 300,
			sync_state TEXT NOT NULL DEFAULT 'pending',
			last_error TEXT NOT NULL DEFAULT '',
			last_sync_at INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL, webhook_secret_ciphertext TEXT NOT NULL DEFAULT '', include_patterns TEXT NOT NULL DEFAULT '[]', exclude_patterns TEXT NOT NULL DEFAULT '[]',
			UNIQUE(org_id, name),
			FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE,
			FOREIGN KEY (connection_id) REFERENCES provisioning_connections(id) ON DELETE RESTRICT
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_repositories_id
                        ON provisioning_repositories(id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_repositories_org
			ON provisioning_repositories(org_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_provisioning_provisioning_resources(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS "provisioning_resources" (
			id TEXT PRIMARY KEY,
			repo_id TEXT,
			kind TEXT NOT NULL DEFAULT 'device',
			device_id TEXT,
			path TEXT NOT NULL,
			config_version INTEGER NOT NULL DEFAULT 0,
			content_hash TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL DEFAULT 'applied',
			last_error TEXT NOT NULL DEFAULT '',
			last_applied_at INTEGER,
			applied_at INTEGER NOT NULL,
			released_at INTEGER,
			FOREIGN KEY (repo_id) REFERENCES provisioning_repositories(id) ON DELETE RESTRICT
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_provisioning_resources_device_owner
			ON provisioning_resources(device_id)
			WHERE released_at IS NULL AND kind = 'device'`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_provisioning_resources_kind_path
			ON provisioning_resources(kind, path)
			WHERE released_at IS NULL AND kind != 'device'`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_provisioning_resources_repo
			ON provisioning_resources(repo_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_provisioning_resources_repo_path
                        ON provisioning_resources(repo_id, path) WHERE released_at IS NULL`); err != nil {
		return err
	}
	return nil
}

var groupProvisioning = Group{
	Name: "provisioning",
	Steps: []Step{
		{ID: "schema_create_provisioning_connections", Seq: 200, Apply: migrate_provisioning_provisioning_connections},
		{ID: "schema_create_provisioning_events", Seq: 200, Apply: migrate_provisioning_provisioning_events},
		{ID: "schema_create_provisioning_job_results", Seq: 200, Apply: migrate_provisioning_provisioning_job_results},
		{ID: "schema_create_provisioning_jobs", Seq: 200, Apply: migrate_provisioning_provisioning_jobs},
		{ID: "schema_create_provisioning_repositories", Seq: 200, Apply: migrate_provisioning_provisioning_repositories},
		{ID: "schema_create_provisioning_resources", Seq: 200, Apply: migrate_provisioning_provisioning_resources},
	},
}
