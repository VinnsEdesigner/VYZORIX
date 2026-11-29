package storage

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

// SettingsOptionRepository implements organization.SettingsOptionRepository.
type SettingsOptionRepository struct {
	db *sql.DB
}

// NewSettingsOptionRepository creates a new SettingsOptionRepository.
func NewSettingsOptionRepository(db *sql.DB) *SettingsOptionRepository {
	return &SettingsOptionRepository{db: db}
}

// List returns every option the organisation has explicitly set.
func (r *SettingsOptionRepository) List(ctx context.Context, orgID string) ([]organization.SettingsOption, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT organization_id, key, value, COALESCE(updated_by, ''), enforced, updated_at
		FROM organization_settings_option
		WHERE organization_id = ?
		ORDER BY key
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var options []organization.SettingsOption

	for rows.Next() {
		var o organization.SettingsOption

		var updatedAt int64
		if err := rows.Scan(&o.OrganizationID, &o.Key, &o.Value, &o.UpdatedBy, &o.Enforced, &updatedAt); err != nil {
			return nil, err
		}

		o.UpdatedAt = time.Unix(updatedAt, 0)
		options = append(options, o)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return options, nil
}

// Apply upserts the set options and deletes the cleared ones in one transaction,
// so a bulk PATCH cannot half-apply.
func (r *SettingsOptionRepository) Apply(ctx context.Context, orgID, updatedBy string, set map[string]string, clearKeys []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() {
		// Rollback after a successful Commit is a no-op, so this is safe on both paths.
		_ = tx.Rollback()
	}()

	now := time.Now().Unix()

	for key, value := range set {
		// `enforced` is deliberately absent from the UPDATE clause: re-setting a
		// value must not silently unlock it. Enforcement is changed only through
		// SetEnforced, so an administrator editing a locked value keeps the lock.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO organization_settings_option (organization_id, key, value, updated_by, updated_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (organization_id, key)
			DO UPDATE SET value = excluded.value, updated_by = excluded.updated_by, updated_at = excluded.updated_at
		`, orgID, key, value, updatedBy, now); err != nil {
			return err
		}
	}

	for _, key := range clearKeys {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM organization_settings_option WHERE organization_id = ? AND key = ?
		`, orgID, key); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// SetEnforced sets or clears the enforced flag on options the organisation has
// already set.
//
// It is one statement over the given keys and never creates a row: a key with no
// value has nothing to enforce, and the service rejects that case before calling.
// Clearing the flag keeps the value, so "stop enforcing" returns the option to a
// plain default rather than removing it.
func (r *SettingsOptionRepository) SetEnforced(ctx context.Context, orgID string, keys []string, enforced bool) error {
	if len(keys) == 0 {
		return nil
	}

	placeholders := make([]string, len(keys))
	args := make([]any, 0, len(keys)+2)
	args = append(args, boolToInt(enforced), orgID)

	for i, key := range keys {
		placeholders[i] = "?"
		args = append(args, key)
	}

	query := `UPDATE organization_settings_option SET enforced = ?
		WHERE organization_id = ? AND key IN (` + strings.Join(placeholders, ",") + `)`

	_, err := r.db.ExecContext(ctx, query, args...)

	return err
}
