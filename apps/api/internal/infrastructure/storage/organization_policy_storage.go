package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
)

// PolicyRepository implements policy.Repository.
type PolicyRepository struct {
	db *sql.DB
}

// NewPolicyRepository creates a new PolicyRepository.
func NewPolicyRepository(db *sql.DB) *PolicyRepository {
	return &PolicyRepository{db: db}
}

// List returns every policy the organisation has explicitly set.
func (r *PolicyRepository) List(ctx context.Context, orgID string) ([]policy.Setting, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT organization_id, key, value, COALESCE(updated_by, ''), updated_at
		FROM organization_policy
		WHERE organization_id = ?
		ORDER BY key
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var settings []policy.Setting

	for rows.Next() {
		var s policy.Setting

		var updatedAt int64
		if err := rows.Scan(&s.OrganizationID, &s.Key, &s.Value, &s.UpdatedBy, &updatedAt); err != nil {
			return nil, err
		}

		s.UpdatedAt = time.Unix(updatedAt, 0)
		settings = append(settings, s)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return settings, nil
}

// Apply upserts the set policies and deletes the cleared ones in one
// transaction, so a bulk PATCH cannot half-apply.
func (r *PolicyRepository) Apply(ctx context.Context, orgID, updatedBy string, set map[string]string, clearKeys []string) error {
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
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO organization_policy (organization_id, key, value, updated_by, updated_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (organization_id, key)
			DO UPDATE SET value = excluded.value, updated_by = excluded.updated_by, updated_at = excluded.updated_at
		`, orgID, key, value, updatedBy, now); err != nil {
			return err
		}
	}

	for _, key := range clearKeys {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM organization_policy WHERE organization_id = ? AND key = ?
		`, orgID, key); err != nil {
			return err
		}
	}

	return tx.Commit()
}
