// Package instancegrant stores instance authority as first-class grant records.
//
// A grant answers the questions a boolean column cannot: who gave this person authority, when,
// why, and — for just-in-time elevation — until when. The effective role is derived from the
// live grants rather than read from a single value, so an expired elevation stops counting
// without anyone having to remember to undo it.
package instancegrant

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

// Source records where a grant came from, so an audit reader can tell a config-driven grant
// from one an administrator made in the console.
type Source string

const (
	SourceBootstrap Source = "bootstrap"
	SourceAPI       Source = "api"
	SourceCLI       Source = "cli"
	SourceJIT       Source = "jit"
)

// Grant is one recorded instance-authority grant.
type Grant struct {
	GrantedAt time.Time
	ExpiresAt *time.Time
	RevokedAt *time.Time
	ID        string
	UserID    string
	Role      permission.InstanceRole
	GrantedBy string
	Reason    string
	Source    Source
}

// Live reports whether the grant currently confers authority.
func (g Grant) Live(now time.Time) bool {
	if g.RevokedAt != nil {
		return false
	}

	return g.ExpiresAt == nil || g.ExpiresAt.After(now)
}

// Repository reads and writes instance grants.
type Repository struct {
	db *sql.DB
}

// NewRepository builds a grant repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// ErrNotFound is returned when a grant id does not exist.
var ErrNotFound = errors.New("instance grant not found")

// Create records a grant. A nil ExpiresAt means permanent; a set one is a just-in-time
// elevation that stops counting on its own.
func (r *Repository) Create(ctx context.Context, g *Grant) error {
	query := `
		INSERT INTO instance_grants (id, user_id, role, granted_by, granted_at, expires_at, reason, source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		g.ID, g.UserID, string(g.Role), nullable(g.GrantedBy),
		g.GrantedAt.UnixMilli(), nullableTime(g.ExpiresAt), nullable(g.Reason), string(g.Source),
	)

	return err
}

// Revoke marks a grant revoked. The row is kept rather than deleted: "who had authority, and
// when it ended" is the question an audit asks, and a deleted row cannot answer it.
func (r *Repository) Revoke(ctx context.Context, id, revokedBy string, at time.Time) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE instance_grants SET revoked_at = ?, revoked_by = ? WHERE id = ? AND revoked_at IS NULL`,
		at.UnixMilli(), nullable(revokedBy), id)
	if err != nil {
		return err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return ErrNotFound
	}

	return nil
}

// RevokeLiveForUser ends every live grant for a user of the given role, which is what a
// demotion through the API does.
func (r *Repository) RevokeLiveForUser(ctx context.Context, userID string, role permission.InstanceRole, revokedBy string, at time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE instance_grants
		SET revoked_at = ?, revoked_by = ?
		WHERE user_id = ? AND role = ? AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > ?)`,
		at.UnixMilli(), nullable(revokedBy), userID, string(role), at.UnixMilli())

	return err
}

// RevokeAllLiveForUser ends every live grant for a user, whatever the role.
//
// A demotion revokes the whole set rather than one role: leaving a live viewer grant behind
// would keep authority the caller just removed, and the resolver would still find it.
func (r *Repository) RevokeAllLiveForUser(ctx context.Context, userID, revokedBy string, at time.Time) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE instance_grants SET revoked_at = ?, revoked_by = ?
WHERE user_id = ? AND revoked_at IS NULL`, at.UnixMilli(), nullable(revokedBy), userID)

	return err
}

// EffectiveRole returns the highest live role a user holds.
//
// The grant table is the authority: it carries expiry, so a lapsed elevation stops counting
// with no cleanup. The role column is consulted only when the user has NO grant rows at all —
// which, after the backfill migration, means only an account that has never been granted
// anything. That fallback exists so a row written before the table existed is still honoured.
//
// One resolver, used by every reader. An earlier version had the guard read the column while
// capabilities read the grants, so the UI offered authority the API refused.
func (r *Repository) EffectiveRole(ctx context.Context, userID string) (permission.InstanceRole, error) {
	now := time.Now().UnixMilli()

	rows, err := r.db.QueryContext(ctx, `
		SELECT role FROM instance_grants
		WHERE user_id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`,
		userID, now)
	if err != nil {
		return permission.InstanceNone, err
	}
	defer func() { _ = rows.Close() }()

	best := permission.InstanceNone

	for rows.Next() {

		var role string
		if scanErr := rows.Scan(&role); scanErr != nil {
			return permission.InstanceNone, scanErr
		}

		parsed := permission.ParseInstanceRole(role)
		if rank(parsed) > rank(best) {
			best = parsed
		}
	}

	if err := rows.Err(); err != nil {
		return permission.InstanceNone, err
	}

	if best != permission.InstanceNone {
		return best, nil
	}

	// No live grant. Fall back to the column only if this user has no grant history at all,
	// so a revoked or expired grant is never resurrected by a stale column value.
	var hasHistory bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM instance_grants WHERE user_id = ?)`, userID).Scan(&hasHistory); err != nil {
		return permission.InstanceNone, err
	}

	if hasHistory {
		return permission.InstanceNone, nil
	}

	var column sql.NullString
	if err := r.db.QueryRowContext(ctx,
		`SELECT instance_role FROM users WHERE id = ?`, userID).Scan(&column); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return permission.InstanceNone, nil
		}

		return permission.InstanceNone, err
	}

	return permission.ParseInstanceRole(column.String), nil
}

// rank orders roles by authority, so "highest live role" is well defined.
func rank(r permission.InstanceRole) int {
	switch r {
	case permission.InstanceAdmin:
		return 2
	case permission.InstanceViewer:
		return 1
	default:
		return 0
	}
}

// ListLiveForUser returns the live grants for one user, newest first.
func (r *Repository) ListLiveForUser(ctx context.Context, userID string) ([]Grant, error) {
	return r.query(ctx, `
		SELECT id, user_id, role, granted_by, granted_at, expires_at, reason, source, revoked_at
		FROM instance_grants
		WHERE user_id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)
		ORDER BY granted_at DESC`, userID, time.Now().UnixMilli())
}

// ListForUser returns every grant for a user, including ended and expired ones. This is the
// audit view: the history of who had what.
func (r *Repository) ListForUser(ctx context.Context, userID string) ([]Grant, error) {
	return r.query(ctx, `
		SELECT id, user_id, role, granted_by, granted_at, expires_at, reason, source, revoked_at
		FROM instance_grants
		WHERE user_id = ?
		ORDER BY granted_at DESC`, userID)
}

func (r *Repository) query(ctx context.Context, q string, args ...any) ([]Grant, error) {
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []Grant

	for rows.Next() {
		var (
			g                    Grant
			grantedBy, reason    sql.NullString
			expiresAt, revokedAt sql.NullInt64
			role, source         string
			grantedAt            int64
		)

		if scanErr := rows.Scan(&g.ID, &g.UserID, &role, &grantedBy, &grantedAt, &expiresAt, &reason, &source, &revokedAt); scanErr != nil {
			return nil, scanErr
		}

		g.Role = permission.ParseInstanceRole(role)
		g.Source = Source(source)
		g.GrantedBy = grantedBy.String
		g.Reason = reason.String
		g.GrantedAt = time.UnixMilli(grantedAt)
		g.ExpiresAt = timePtr(expiresAt)
		g.RevokedAt = timePtr(revokedAt)

		out = append(out, g)
	}

	return out, rows.Err()
}

func nullable(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func nullableTime(t *time.Time) sql.NullInt64 {
	if t == nil {
		return sql.NullInt64{}
	}

	return sql.NullInt64{Int64: t.UnixMilli(), Valid: true}
}

func timePtr(n sql.NullInt64) *time.Time {
	if !n.Valid {
		return nil
	}

	t := time.UnixMilli(n.Int64)

	return &t
}

// CountAdmins reports how many enabled users currently hold instance admin authority.
//
// This is the count the last-admin invariant depends on, so it reads the same store the guard
// reads. Counting the role column instead made a grant-only admin invisible, which let the
// guard permit a change that left the deployment with nobody who could administer it.
func (r *Repository) CountAdmins(ctx context.Context) (int, error) {
	var count int

	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(DISTINCT g.user_id)
FROM instance_grants g
JOIN users u ON u.id = g.user_id
WHERE g.role = ? AND g.revoked_at IS NULL
  AND (g.expires_at IS NULL OR g.expires_at > ?)
  AND u.disabled_at IS NULL`,
		string(permission.InstanceAdmin), time.Now().UnixMilli()).Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// ListLiveRoles returns every user id that currently holds instance authority, with the role.
//
// Used where a caller needs the whole set — the admins listing — without one query per user.
func (r *Repository) ListLiveRoles(ctx context.Context) (map[string]permission.InstanceRole, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT user_id, role FROM instance_grants
WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`,
		time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := map[string]permission.InstanceRole{}

	for rows.Next() {
		var userID, role string
		if scanErr := rows.Scan(&userID, &role); scanErr != nil {
			return nil, scanErr
		}

		parsed := permission.ParseInstanceRole(role)
		if rank(parsed) > rank(out[userID]) {
			out[userID] = parsed
		}
	}

	return out, rows.Err()
}
