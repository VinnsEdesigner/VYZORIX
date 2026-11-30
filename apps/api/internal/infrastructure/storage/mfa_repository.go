package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/mfa"
)

// MFARepository persists pending enrollments and login challenges. Enrollment
// secrets are encrypted at rest; challenge tokens are stored only as hashes.
type MFARepository struct {
	db     *sql.DB
	cipher *secretCipher
}

// NewMFARepository creates an MFA repository keyed by the session secret.
func NewMFARepository(db *sql.DB, secret string) *MFARepository {
	return &MFARepository{db: db, cipher: newSecretCipher(secret)}
}

func (r *MFARepository) CreateEnrollment(ctx context.Context, e *mfa.Enrollment) error {
	secret, err := r.cipher.encrypt(e.Secret)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO mfa_enrollments (id, user_id, secret_ciphertext, secret_mac, expires_at, attempts, created_at)
		VALUES (?, ?, ?, ?, ?, 0, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			id = excluded.id,
			secret_ciphertext = excluded.secret_ciphertext,
			secret_mac = excluded.secret_mac,
			expires_at = excluded.expires_at,
			attempts = 0,
			created_at = excluded.created_at`,
		e.ID, e.UserID, secret, e.SecretMAC, e.ExpiresAt.UnixMilli(), e.CreatedAt.UnixMilli())
	return err
}

func (r *MFARepository) GetEnrollment(ctx context.Context, userID string) (*mfa.Enrollment, error) {
	var (
		e        mfa.Enrollment
		secret   string
		expires  int64
		created  int64
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, secret_ciphertext, secret_mac, expires_at, attempts, created_at
		FROM mfa_enrollments WHERE user_id = ?`, userID).
		Scan(&e.ID, &e.UserID, &secret, &e.SecretMAC, &expires, &e.Attempts, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, mfa.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e.Secret = r.cipher.decrypt(secret)
	e.ExpiresAt = time.UnixMilli(expires)
	e.CreatedAt = time.UnixMilli(created)
	return &e, nil
}

func (r *MFARepository) DeleteEnrollment(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM mfa_enrollments WHERE user_id = ?`, userID)
	return err
}

func (r *MFARepository) IncrementEnrollmentAttempts(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE mfa_enrollments SET attempts = attempts + 1 WHERE user_id = ?`, userID)
	return err
}

func (r *MFARepository) CreateChallenge(ctx context.Context, c *mfa.Challenge) error {
	_, _ = r.db.ExecContext(ctx, `DELETE FROM mfa_challenges WHERE expires_at < ?`, time.Now().UnixMilli())
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO mfa_challenges (id, user_id, token_hash, expires_at, consumed_at, attempts, created_at)
		VALUES (?, ?, ?, ?, NULL, 0, ?)`,
		c.ID, c.UserID, c.TokenHash, c.ExpiresAt.UnixMilli(), c.CreatedAt.UnixMilli())
	return err
}

func (r *MFARepository) GetChallengeByTokenHash(ctx context.Context, tokenHash string) (*mfa.Challenge, error) {
	var (
		c         mfa.Challenge
		expires   int64
		created   int64
		consumed  sql.NullInt64
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, token_hash, expires_at, consumed_at, attempts, created_at
		FROM mfa_challenges WHERE token_hash = ?`, tokenHash).
		Scan(&c.ID, &c.UserID, &c.TokenHash, &expires, &consumed, &c.Attempts, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, mfa.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.ExpiresAt = time.UnixMilli(expires)
	c.CreatedAt = time.UnixMilli(created)
	if consumed.Valid {
		t := time.UnixMilli(consumed.Int64)
		c.ConsumedAt = &t
	}
	return &c, nil
}

func (r *MFARepository) ConsumeChallenge(ctx context.Context, id string, at time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx,
		`UPDATE mfa_challenges SET consumed_at = ? WHERE id = ? AND consumed_at IS NULL`,
		at.UnixMilli(), id)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *MFARepository) IncrementChallengeAttempts(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE mfa_challenges SET attempts = attempts + 1 WHERE id = ?`, id)
	return err
}

var _ mfa.Repository = (*MFARepository)(nil)
