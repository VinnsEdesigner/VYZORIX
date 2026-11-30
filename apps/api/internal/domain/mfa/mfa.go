package mfa

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("mfa record not found")
	ErrExpired  = errors.New("mfa challenge expired")
	ErrConsumed = errors.New("mfa challenge already consumed")
	ErrMismatch = errors.New("mfa record does not match")
)

// Enrollment is a pending MFA enrollment. The secret is stored encrypted by the
// repository; callers only ever see the plaintext in the enrollment response.
type Enrollment struct {
	ID        string
	UserID    string
	Secret    string
	SecretMAC string
	ExpiresAt time.Time
	CreatedAt time.Time
	Attempts  int
}

// IsExpired reports whether the enrollment window has closed.
func (e *Enrollment) IsExpired() bool {
	return time.Now().After(e.ExpiresAt)
}

// Challenge is a short-lived login MFA challenge. Only the hash of the token is
// persisted; the plaintext token is returned to the client once.
type Challenge struct {
	ID         string
	UserID     string
	TokenHash  string
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedAt  time.Time
	Attempts   int
}

// IsExpired reports whether the challenge has lapsed.
func (c *Challenge) IsExpired() bool {
	return time.Now().After(c.ExpiresAt)
}

// IsConsumed reports whether the challenge has already been used.
func (c *Challenge) IsConsumed() bool {
	return c.ConsumedAt != nil
}

// Repository persists pending enrollments and login challenges.
type Repository interface {
	CreateEnrollment(ctx context.Context, e *Enrollment) error
	GetEnrollment(ctx context.Context, userID string) (*Enrollment, error)
	DeleteEnrollment(ctx context.Context, userID string) error
	IncrementEnrollmentAttempts(ctx context.Context, userID string) error

	CreateChallenge(ctx context.Context, c *Challenge) error
	GetChallengeByTokenHash(ctx context.Context, tokenHash string) (*Challenge, error)
	ConsumeChallenge(ctx context.Context, id string, at time.Time) (bool, error)
	IncrementChallengeAttempts(ctx context.Context, id string) error
}
