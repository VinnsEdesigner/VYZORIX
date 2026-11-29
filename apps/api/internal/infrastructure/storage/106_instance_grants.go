package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

// backfillRow is one legacy value waiting to be written as an option row.
type backfillRow struct {
	orgID string
	value string
}

// migrateInstanceGrants makes instance authority a first-class grant record.
//
// Until now the role lived in a single column on users: it could not say who granted it, when,
// why, or for how long. That is the difference between a flag and a grant, and it is what
// just-in-time elevation needs — an elevation that expires must be a row with an expiry, not
// a value someone has to remember to undo.
//
// The existing column is kept and kept authoritative for reading: it is backfilled into the
// table once, then maintained alongside. Dropping it would break every existing query for a
// benefit this change does not need.
//
// It also creates the two organisation settings tables, which are new and therefore need no
// ALTER path of their own: the per-option preference store (with the enforced flag) and the
// policy store. They are created here rather than in a new migration because no deployed
// database has them yet, so a fresh migration would only be another step to apply for nothing.
func migrateInstanceGrants(tx *sql.Tx) error {
	ctx := context.Background()

	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS instance_grants (
			id           TEXT PRIMARY KEY,
			user_id      TEXT NOT NULL,
			role         TEXT NOT NULL CHECK (role IN ('instance_admin', 'instance_viewer')),
			granted_by   TEXT,
			granted_at   INTEGER NOT NULL,
			expires_at   INTEGER,
			reason       TEXT,
			source       TEXT NOT NULL CHECK (source IN ('bootstrap', 'api', 'cli', 'jit')),
			revoked_at   INTEGER,
			revoked_by   TEXT,
			UNIQUE (user_id, role, granted_at)
		)`,
		// The effective-role read is "the live grant for this user", so the index carries the
		// user and the columns that decide liveness.
		`CREATE INDEX IF NOT EXISTS idx_instance_grants_user
			ON instance_grants(user_id, revoked_at, expires_at)`,
		// Expiry sweeps scan by time.
		`CREATE INDEX IF NOT EXISTS idx_instance_grants_expiry
			ON instance_grants(expires_at)`,
		// One row per preference the organisation has set. Not a JSON blob: a key
		// that was never set must be absent so the cascade can treat it as
		// "inherit". `enforced` marks the row binding, overriding every member's
		// personal value; it defaults to 0, a plain default.
		`CREATE TABLE IF NOT EXISTS organization_settings_option (
			organization_id TEXT NOT NULL,
			key             TEXT NOT NULL,
			value           TEXT NOT NULL,
			updated_by      TEXT,
			updated_at      INTEGER NOT NULL,
			enforced        INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (organization_id, key),
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_org_settings_option_org
			ON organization_settings_option(organization_id)`,
		// The organisation-level policy store: binding decisions no member can
		// inherit or override (kill-switches, membership, retention, notification
		// floor). Separate table because the vocabulary and the unset semantics
		// differ from a preference.
		`CREATE TABLE IF NOT EXISTS organization_policy (
			organization_id TEXT NOT NULL,
			key             TEXT NOT NULL,
			value           TEXT NOT NULL,
			updated_by      TEXT,
			updated_at      INTEGER NOT NULL,
			PRIMARY KEY (organization_id, key),
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_org_policy_org
			ON organization_policy(organization_id)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil && !strings.Contains(err.Error(), "already exists") {
			return err
		}
	}

	// Backfill: every existing administrator becomes a grant record, attributed to bootstrap
	// because that is how the role got there.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO instance_grants (user_id, id, role, granted_at, source, reason)
		SELECT u.id, 'grant-bootstrap-' || u.id, u.instance_role, u.created_at,
		       'bootstrap', 'backfilled from users.instance_role'
		FROM users u
		WHERE u.instance_role IN ('instance_admin', 'instance_viewer')
		  AND NOT EXISTS (SELECT 1 FROM instance_grants g WHERE g.user_id = u.id)
	`); err != nil && !strings.Contains(err.Error(), "UNIQUE") {
		return err
	}

	// Copy the legacy fixed preference columns into the option table once, so a
	// deployed database keeps the defaults its members were already inheriting.
	return backfillOrganizationSettingsOptions(tx)
}

func backfillOrganizationSettingsOptions(tx *sql.Tx) error {
	for _, col := range organization.LegacyPreferenceColumns {
		rows, err := readLegacyOptionColumn(tx, col.Column)
		if err != nil {
			return err
		}

		if err := insertBackfilledOptions(tx, col.Key, rows); err != nil {
			return err
		}
	}

	return nil
}

// readLegacyOptionColumn returns the non-empty values of one legacy column.
// The column name comes from the fixed list in the domain package, never from
// user input.
func readLegacyOptionColumn(tx *sql.Tx, column string) ([]backfillRow, error) {
	query := `SELECT organization_id, ` + column + ` FROM organization_settings WHERE ` + column + ` <> ''`
	rows, err := tx.QueryContext(context.Background(), query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []backfillRow

	for rows.Next() {
		var r backfillRow
		if err := rows.Scan(&r.orgID, &r.value); err != nil {
			return nil, err
		}

		out = append(out, r)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

func insertBackfilledOptions(tx *sql.Tx, key string, batch []backfillRow) error {
	now := time.Now().Unix()

	for _, r := range batch {
		encoded, err := json.Marshal(r.value)
		if err != nil {
			return err
		}

		// ON CONFLICT DO NOTHING: a row already in the new table wins, so a
		// re-run cannot clobber a value changed since the backfill.
		if _, err := tx.ExecContext(context.Background(), `
			INSERT INTO organization_settings_option (organization_id, key, value, updated_by, updated_at)
			VALUES (?, ?, ?, '', ?)
			ON CONFLICT (organization_id, key) DO NOTHING
		`, r.orgID, key, string(encoded), now); err != nil {
			return err
		}
	}

	return nil
}
