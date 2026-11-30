// SPDX-License-Identifier: Apache-2.0
// schema group: organizations (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_organizations_invitations(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS invitations (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			email TEXT NOT NULL,
			role TEXT NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
			status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'expired')),
			token TEXT NOT NULL UNIQUE,
			inviter_notes TEXT,
			invitee_notes TEXT,
			invited_by TEXT NOT NULL,
			invited_at INTEGER NOT NULL,
			responded_at INTEGER,
			responder_id TEXT,
			expires_at INTEGER NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations(id),
			FOREIGN KEY (invited_by) REFERENCES "users"(id),
			FOREIGN KEY (responder_id) REFERENCES "users"(id)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_invitations_email ON invitations(email)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_invitations_org_status ON invitations(organization_id, status)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_invitations_token ON invitations(token)`); err != nil {
		return err
	}
	return nil
}

func migrate_organizations_organization_members(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS "organization_members" ("id" TEXT PRIMARY KEY, "organization_id" TEXT NOT NULL, "user_id" TEXT NOT NULL, "role" TEXT NOT NULL, "invited_by" TEXT, "joined_at" INTEGER NOT NULL, "removed_at" INTEGER, "status" TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'removed')) DEFAULT 'active', "suspended_at" INTEGER)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_org_members_operator ON organization_members(user_id)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_org_members_org ON organization_members(organization_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_organizations_organization_policy(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS organization_policy (
			organization_id TEXT NOT NULL,
			key             TEXT NOT NULL,
			value           TEXT NOT NULL,
			updated_by      TEXT,
			updated_at      INTEGER NOT NULL,
			PRIMARY KEY (organization_id, key),
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_org_policy_org
			ON organization_policy(organization_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_organizations_organization_settings(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS organization_settings (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL UNIQUE,
			timezone TEXT NOT NULL DEFAULT 'UTC',
			date_format TEXT NOT NULL DEFAULT 'YYYY-MM-DD',
			alert_cooldown_minutes INTEGER NOT NULL DEFAULT 15,
			default_thresholds JSONB,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL, theme TEXT NOT NULL DEFAULT '', week_start TEXT NOT NULL DEFAULT '',
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_org_settings_org ON organization_settings(organization_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_organizations_organization_settings_option(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS organization_settings_option (
			organization_id TEXT NOT NULL,
			key             TEXT NOT NULL,
			value           TEXT NOT NULL,
			updated_by      TEXT,
			updated_at      INTEGER NOT NULL,
			enforced        INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (organization_id, key),
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_org_settings_option_org
			ON organization_settings_option(organization_id)`); err != nil {
		return err
	}
	return nil
}

func migrate_organizations_organizations(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS organizations (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			created_by TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			deleted_at INTEGER,
			is_active INTEGER NOT NULL DEFAULT 1,
			max_members INTEGER NOT NULL DEFAULT 2, quotas TEXT DEFAULT '{}',
			FOREIGN KEY (created_by) REFERENCES "users"(id),
			UNIQUE(created_by, name)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_organizations_created_by ON organizations(created_by)`); err != nil {
		return err
	}
	return nil
}

var groupOrganizations = Group{
	Name: "organizations",
	Steps: []Step{
		{ID: "schema_create_invitations", Seq: 200, Apply: migrate_organizations_invitations},
		{ID: "schema_create_organization_members", Seq: 200, Apply: migrate_organizations_organization_members},
		{ID: "schema_create_organization_policy", Seq: 200, Apply: migrate_organizations_organization_policy},
		{ID: "schema_create_organization_settings", Seq: 200, Apply: migrate_organizations_organization_settings},
		{ID: "schema_create_organization_settings_option", Seq: 200, Apply: migrate_organizations_organization_settings_option},
		{ID: "schema_create_organizations", Seq: 200, Apply: migrate_organizations_organizations},
	},
}
