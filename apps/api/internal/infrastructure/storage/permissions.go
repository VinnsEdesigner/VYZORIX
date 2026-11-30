// SPDX-License-Identifier: Apache-2.0
// schema group: permissions (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_permissions_permission_elevations(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS permission_elevations (
		id          TEXT PRIMARY KEY,
		org_id      TEXT NOT NULL,
		user_id     TEXT NOT NULL,
		action      TEXT NOT NULL,
		scope       TEXT NOT NULL,
		granted_by  TEXT NOT NULL,
		granted_at  INTEGER NOT NULL,
		expires_at  INTEGER NOT NULL,
		reason      TEXT,
		revoked_at  INTEGER,
		revoked_by  TEXT,
		-- A super admin can let the grantee pass this same permission on to another
		-- lower-role member. Default 0: being granted a permission is not the same as
		-- being allowed to delegate it.
		delegable   INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_permission_elevations_org
			ON permission_elevations(org_id, granted_at DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_permission_elevations_user
			ON permission_elevations(user_id, org_id, revoked_at, expires_at)`); err != nil {
		return err
	}
	return nil
}

func migrate_permissions_resource_permissions(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS resource_permissions (
		id            TEXT PRIMARY KEY,
		org_id        TEXT NOT NULL,
		subject_type  TEXT NOT NULL,
		subject_id    TEXT NOT NULL,
		actions       TEXT NOT NULL,
		scope         TEXT NOT NULL,
		is_managed    INTEGER NOT NULL DEFAULT 0,
		is_inherited  INTEGER NOT NULL DEFAULT 0,
		created_at    INTEGER NOT NULL,
		updated_at    INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_rp_org ON resource_permissions(org_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_rp_subject ON resource_permissions(subject_type, subject_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_rp_unique ON resource_permissions(org_id, subject_type, subject_id, scope)`); err != nil {
		return err
	}
	return nil
}

var groupPermissions = Group{
	Name: "permissions",
	Steps: []Step{
		{ID: "schema_create_permission_elevations", Seq: 200, Apply: migrate_permissions_permission_elevations},
		{ID: "schema_create_resource_permissions", Seq: 200, Apply: migrate_permissions_resource_permissions},
	},
}
