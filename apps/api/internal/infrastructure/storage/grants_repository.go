package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

// GrantRepository is the persistence implementation for ResourcePermissions.
// It optionally caches ListEffective results in a TTL cache to skip the
// database on repeated authorization checks within the TTL window.
type GrantRepository struct {
	db    *sql.DB
	cache *permission.Cache
}

// NewGrantRepository creates a new GrantRepository without caching.
func NewGrantRepository(db *sql.DB) *GrantRepository {
	return &GrantRepository{db: db}
}

// NewGrantRepositoryWithCache creates a GrantRepository with a permission cache.
func NewGrantRepositoryWithCache(db *sql.DB, cache *permission.Cache) *GrantRepository {
	return &GrantRepository{db: db, cache: cache}
}

func actionsColumn(actions []permission.Action) string {
	parts := make([]string, len(actions))
	for i, a := range actions {
		parts[i] = string(a)
	}
	return strings.Join(parts, ",")
}

func parseActions(col string) []permission.Action {
	if col == "" {
		return nil
	}
	parts := strings.Split(col, ",")
	out := make([]permission.Action, 0, len(parts))
	for _, p := range parts {
		out = append(out, permission.Action(strings.TrimSpace(p)))
	}
	return out
}

func scanPermission(scanner interface{ Scan(...any) error }) (*permission.ResourcePermission, error) {
	var p permission.ResourcePermission
	var actionsCol string
	var managed, inherited int
	if err := scanner.Scan(&p.ID, &p.OrgID, &p.SubjectType, &p.SubjectID, &actionsCol, &p.Scope, &managed, &inherited, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.Actions = parseActions(actionsCol)
	p.IsManaged = managed != 0
	p.IsInherited = inherited != 0
	return &p, nil
}

// Save upserts a ResourcePermission (idempotent on org+subject+scope).
func (r *GrantRepository) Save(ctx context.Context, p *permission.ResourcePermission) error {
	now := time.Now().UnixMilli()
	if p.CreatedAt == 0 {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	managed := 0
	if p.IsManaged {
		managed = 1
	}
	inherited := 0
	if p.IsInherited {
		inherited = 1
	}
	query := `
		INSERT INTO resource_permissions (id, org_id, subject_type, subject_id, actions, scope, is_managed, is_inherited, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(org_id, subject_type, subject_id, scope) DO UPDATE SET actions = excluded.actions, is_managed = excluded.is_managed, is_inherited = excluded.is_inherited, updated_at = excluded.updated_at
	`
	if _, err := r.db.ExecContext(ctx, query, p.ID, p.OrgID, string(p.SubjectType), p.SubjectID, actionsColumn(p.Actions), p.Scope, managed, inherited, p.CreatedAt, p.UpdatedAt); err != nil {
		return err
	}
	r.invalidateAfterMutation(p, ctx)
	return nil
}

// ListEffective returns all grants a user can act with in an org: their
// user-direct grants UNION grants on teams they belong to. A single query
// joins through device_group_members so the evaluator sees the full effective
// set without N+1 lookups. Results are cached within the TTL window.
func (r *GrantRepository) ListEffective(ctx context.Context, userID, orgID string) ([]*permission.ResourcePermission, error) {
	if cached := r.cache.Get(userID, orgID); cached != nil {
		return liveOnly(cached), nil
	}
	query := `
		SELECT id, org_id, subject_type, subject_id, actions, scope, is_managed, is_inherited, created_at, updated_at
		FROM resource_permissions
		WHERE org_id = ? AND subject_type = 'operator' AND subject_id = ?
		UNION ALL
		SELECT rp.id, rp.org_id, rp.subject_type, rp.subject_id, rp.actions, rp.scope, rp.is_managed, rp.is_inherited, rp.created_at, rp.updated_at
		FROM resource_permissions rp
		INNER JOIN device_group_members dgm ON dgm.group_id = rp.subject_id
		WHERE rp.org_id = ? AND rp.subject_type = 'team' AND dgm.user_id = ?
	`
	rows, err := r.db.QueryContext(ctx, query, orgID, userID, orgID, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*permission.ResourcePermission
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	elevations, err := r.listLiveElevations(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	out = append(out, elevations...)
	r.cache.Put(userID, orgID, out)

	return liveOnly(out), nil
}

// liveOnly drops elevations whose deadline has passed. It runs on both the cache hit and
// the database read, so a 30s cache can never serve authority the clock has withdrawn.
func liveOnly(perms []*permission.ResourcePermission) []*permission.ResourcePermission {
	now := time.Now().UnixMilli()
	out := make([]*permission.ResourcePermission, 0, len(perms))
	for _, p := range perms {
		if p.ExpiresAt > 0 && p.ExpiresAt <= now {
			continue
		}
		out = append(out, p)
	}

	return out
}

// listLiveElevations returns the user's time-boxed grants in the org as effective
// ResourcePermissions. Only rows that are neither revoked nor expired are returned.
func (r *GrantRepository) listLiveElevations(ctx context.Context, userID, orgID string) ([]*permission.ResourcePermission, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, org_id, user_id, action, scope, granted_at, expires_at, delegable
		FROM permission_elevations
		WHERE org_id = ? AND user_id = ? AND revoked_at IS NULL AND expires_at > ?
	`, orgID, userID, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*permission.ResourcePermission
	for rows.Next() {
		var (
			id, org, user, action, scope string
			grantedAt, expiresAt         int64
			delegable                    int
		)
		if err := rows.Scan(&id, &org, &user, &action, &scope, &grantedAt, &expiresAt, &delegable); err != nil {
			return nil, err
		}
		out = append(out, &permission.ResourcePermission{
			ID:          id,
			OrgID:       org,
			SubjectType: permission.SubjectOperator,
			SubjectID:   user,
			Actions:     []permission.Action{permission.Action(action)},
			Scope:       scope,
			CreatedAt:   grantedAt,
			UpdatedAt:   grantedAt,
			ExpiresAt:   expiresAt,
			Delegable:   delegable != 0,
		})
	}

	return out, rows.Err()
}

// CreateElevation persists a time-boxed grant and drops the target's cached effective set.
func (r *GrantRepository) CreateElevation(ctx context.Context, e *permission.Elevation) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO permission_elevations (id, org_id, user_id, action, scope, granted_by, granted_at, expires_at, reason, delegable)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, e.ID, e.OrgID, e.UserID, string(e.Action), e.Scope, e.GrantedBy, e.GrantedAt, e.ExpiresAt, e.Reason, boolInt(e.Delegable))
	if err != nil {
		return err
	}
	r.cache.InvalidateUser(e.UserID)

	return nil
}

// GetElevation returns one elevation, or permission.ErrElevationNotFound.
func (r *GrantRepository) GetElevation(ctx context.Context, id string) (*permission.Elevation, error) {
	var (
		e                 permission.Elevation
		action            string
		reason, revokedBy sql.NullString
		revokedAt         sql.NullInt64
		delegable         int
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT id, org_id, user_id, action, scope, granted_by, granted_at, expires_at, reason, revoked_at, revoked_by, delegable
		FROM permission_elevations WHERE id = ?
	`, id).Scan(&e.ID, &e.OrgID, &e.UserID, &action, &e.Scope, &e.GrantedBy, &e.GrantedAt, &e.ExpiresAt, &reason, &revokedAt, &revokedBy, &delegable)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, permission.ErrElevationNotFound
	}
	if err != nil {
		return nil, err
	}
	e.Action = permission.Action(action)
	e.Reason = reason.String
	e.RevokedAt = revokedAt.Int64
	e.RevokedBy = revokedBy.String
	e.Delegable = delegable != 0

	return &e, nil
}

// ListElevations returns the org's elevations, optionally filtered to one user, newest first.
func (r *GrantRepository) ListElevations(ctx context.Context, orgID, userID string) ([]*permission.Elevation, error) {
	query := `
		SELECT id, org_id, user_id, action, scope, granted_by, granted_at, expires_at, reason, revoked_at, revoked_by, delegable
		FROM permission_elevations WHERE org_id = ?`
	args := []any{orgID}
	if userID != "" {
		query += " AND user_id = ?"
		args = append(args, userID)
	}
	query += " ORDER BY granted_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*permission.Elevation
	for rows.Next() {
		var (
			e                 permission.Elevation
			action            string
			reason, revokedBy sql.NullString
			revokedAt         sql.NullInt64
			delegable         int
		)
		if err := rows.Scan(&e.ID, &e.OrgID, &e.UserID, &action, &e.Scope, &e.GrantedBy, &e.GrantedAt, &e.ExpiresAt, &reason, &revokedAt, &revokedBy, &delegable); err != nil {
			return nil, err
		}
		e.Action = permission.Action(action)
		e.Reason = reason.String
		e.RevokedAt = revokedAt.Int64
		e.RevokedBy = revokedBy.String
		e.Delegable = delegable != 0
		out = append(out, &e)
	}

	return out, rows.Err()
}

// RevokeElevation marks an elevation revoked and drops the target's cached effective set.
func (r *GrantRepository) RevokeElevation(ctx context.Context, id, revokedBy string) (bool, error) {
	var userID string
	err := r.db.QueryRowContext(ctx, `SELECT user_id FROM permission_elevations WHERE id = ?`, id).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	res, err := r.db.ExecContext(ctx, `
		UPDATE permission_elevations SET revoked_at = ?, revoked_by = ? WHERE id = ? AND revoked_at IS NULL
	`, time.Now().UnixMilli(), revokedBy, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if n > 0 {
		r.cache.InvalidateUser(userID)
	}

	return n > 0, err
}

// ListByOrg returns all ResourcePermissions in an org (admin view).
func (r *GrantRepository) ListByOrg(ctx context.Context, orgID string) ([]*permission.ResourcePermission, error) {
	query := `SELECT id, org_id, subject_type, subject_id, actions, scope, is_managed, is_inherited, created_at, updated_at FROM resource_permissions WHERE org_id = ?`
	rows, err := r.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*permission.ResourcePermission
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Revoke deletes a grant by id, returning whether one was removed.
func (r *GrantRepository) Revoke(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM resource_permissions WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if n > 0 {
		r.cache.InvalidateAll()
	}
	return n > 0, err
}

// RevokeForSubject removes all grants for a subject (e.g. when a team is deleted).
func (r *GrantRepository) RevokeForSubject(ctx context.Context, subjectType permission.SubjectType, subjectID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM resource_permissions WHERE subject_type = ? AND subject_id = ?`, string(subjectType), subjectID)
	if err == nil {
		r.cache.InvalidateAll()
	}
	return err
}

// invalidateAfterMutation clears cache entries affected by a grant mutation.
// A user-direct grant invalidates that user's entries; a team grant
// invalidates the entire org (since team grants affect every team member).
func (r *GrantRepository) invalidateAfterMutation(p *permission.ResourcePermission, _ context.Context) {
	if r.cache == nil {
		return
	}
	if p.SubjectType == permission.SubjectTeam {
		r.cache.InvalidateOrg(p.OrgID)
		return
	}
	r.cache.InvalidateAll()
}

// boolInt renders a flag for SQLite's integer booleans.
func boolInt(value bool) int {
	if value {
		return 1
	}

	return 0
}
