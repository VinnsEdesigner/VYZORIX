package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/mfa"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
)

const (
	mfaEnrollmentTTL = 10 * time.Minute
	mfaChallengeTTL  = 5 * time.Minute
	mfaMaxAttempts   = 5
)

// ErrMFAUnavailable is returned when the MFA persistence layer is not wired.
var ErrMFAUnavailable = errors.New("mfa store unavailable")

// MFAEnrollmentResult is the pending-enrollment response.
type MFAEnrollmentResult struct {
	ExpiresAt    time.Time
	EnrollmentID string
	Secret       string
	URI          string
}

// MFAVerifySetupResult is the activation response. The backup codes are
// plaintext and must be shown once; only their hashes are stored.
type MFAVerifySetupResult struct {
	EnrolledAt  time.Time
	BackupCodes []string
}

// MFAStatus is the detailed status returned to the account screen.
type MFAStatus struct {
	EnrolledAt               *time.Time
	LastVerifiedAt           *time.Time
	Method                   string
	BackupCodesRemaining     int
	Enabled                  bool
	RequiredByOrg            bool
	RequiredForInstanceAdmin bool
}

func (s *AuthService) mfaTOTP(secret, email, userID string) *infraauth.TOTP {
	cfg := infraauth.DefaultTOTPConfig()
	cfg.AccountName = email
	cfg.Issuer = fmt.Sprintf("Vyzorix-%s", userID[:8])
	return infraauth.NewTOTP(secret, cfg)
}

// NeedsMFAEnrollment reports whether the account is required to enroll MFA.
func NeedsMFAEnrollment(user *userdomain.User) bool {
	return user.InstanceRole == permission.InstanceAdmin && !user.HasMFA()
}

// StartMFAEnrollment creates a pending enrollment. The secret is persisted
// encrypted and is only returned here once.
func (s *AuthService) StartMFAEnrollment(ctx context.Context, userID, email string) (*MFAEnrollmentResult, error) {
	if s.mfaRepo == nil {
		return nil, ErrMFAUnavailable
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.HasMFA() {
		return nil, application.ErrForbidden
	}

	secret, err := infraauth.GenerateSecret()
	if err != nil {
		return nil, err
	}
	binding := infraauth.CreateMFASecretBinding(userID, secret)
	now := time.Now()
	enrollment := &mfa.Enrollment{
		ID:        uuid.NewString(),
		UserID:    userID,
		Secret:    secret,
		SecretMAC: binding.MAC,
		ExpiresAt: now.Add(mfaEnrollmentTTL),
		CreatedAt: now,
	}
	if err := s.mfaRepo.CreateEnrollment(ctx, enrollment); err != nil {
		return nil, err
	}

	cfg := s.mfaTOTP(secret, email, userID)
	return &MFAEnrollmentResult{
		EnrollmentID: enrollment.ID,
		Secret:       secret,
		URI:          cfg.ProvisioningURI(),
		ExpiresAt:    enrollment.ExpiresAt,
	}, nil
}

// VerifyMFASetup verifies the pending secret, enables MFA, and returns the
// plaintext backup codes once. The current session is marked verified so the
// enrollment flow does not sign the user out.
func (s *AuthService) VerifyMFASetup(ctx context.Context, userID, enrollmentID, code, sessionID string) (*MFAVerifySetupResult, error) {
	if s.mfaRepo == nil {
		return nil, ErrMFAUnavailable
	}

	enrollment, err := s.mfaRepo.GetEnrollment(ctx, userID)
	if err != nil {
		return nil, application.ErrInvalidInput
	}
	if enrollment.ID != enrollmentID || enrollment.IsExpired() {
		_ = s.mfaRepo.IncrementEnrollmentAttempts(ctx, userID)
		return nil, application.ErrInvalidInput
	}
	if enrollment.Attempts >= mfaMaxAttempts {
		_ = s.mfaRepo.DeleteEnrollment(ctx, userID)
		return nil, application.ErrInvalidInput
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.HasMFA() {
		return nil, application.ErrForbidden
	}
	if !s.mfaTOTP(enrollment.Secret, user.Email, userID).Verify(code) {
		_ = s.mfaRepo.IncrementEnrollmentAttempts(ctx, userID)
		return nil, application.ErrInvalidCredentials
	}
	if !infraauth.VerifyMFASecretBinding(userID, infraauth.MFASecretBinding{
		Secret: enrollment.Secret,
		MAC:    enrollment.SecretMAC,
	}) {
		return nil, application.ErrForbidden
	}

	codes, err := infraauth.GenerateBackupCodes(8)
	if err != nil {
		return nil, err
	}
	hashed := infraauth.HashBackupCodes(codes)

	now := time.Now()
	if err := s.userRepo.ActivateMFA(ctx, userID, enrollment.Secret, enrollment.SecretMAC, hashed, now, now); err != nil {
		return nil, err
	}
	_ = s.mfaRepo.DeleteEnrollment(ctx, userID)

	if sessionID != "" {
		_ = s.sessionRepo.SetMFAVerifiedAt(ctx, sessionID, now)
	}
	if s.refreshTokenRepo != nil {
		_ = s.refreshTokenRepo.RevokeAllForUser(ctx, userID)
	}

	return &MFAVerifySetupResult{EnrolledAt: now, BackupCodes: codes}, nil
}

// GetMFAStatus returns the detailed enrollment state.
func (s *AuthService) GetMFAStatus(ctx context.Context, userID, orgID string) (*MFAStatus, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	detail, err := s.userRepo.GetMFAStatusDetail(ctx, userID)
	if err != nil {
		return nil, err
	}

	requiredOrg := false
	if orgID != "" {
		requiredOrg = s.requiresMFAInOrg(ctx, user, orgID)
	}

	status := &MFAStatus{
		Enabled:                  user.HasMFA(),
		RequiredByOrg:            requiredOrg,
		RequiredForInstanceAdmin: user.InstanceRole == permission.InstanceAdmin,
		EnrolledAt:               detail.EnrolledAt,
		LastVerifiedAt:           detail.LastVerifiedAt,
		BackupCodesRemaining:     detail.BackupCodesRemaining,
		Method:                   "totp",
	}
	if !status.Enabled {
		status.EnrolledAt = nil
		status.LastVerifiedAt = nil
		status.BackupCodesRemaining = 0
	}
	return status, nil
}

// VerifyTOTPForUser verifies a code without creating a session. It is used by
// step-up flows and by account mutations that need proof of possession.
func (s *AuthService) VerifyTOTPForUser(ctx context.Context, userID, code string) (*userdomain.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !user.HasMFA() {
		return nil, application.ErrForbidden
	}
	if user.MFASecret != "" {
		binding := infraauth.MFASecretBinding{Secret: user.MFASecret, MAC: user.MFASecretMAC}
		if !infraauth.VerifyMFASecretBinding(userID, binding) {
			return nil, application.ErrForbidden
		}
	}
	if !s.mfaTOTP(user.MFASecret, user.Email, userID).Verify(code) {
		return nil, application.ErrInvalidCredentials
	}
	return user, nil
}

// VerifyMFACode verifies a TOTP code and creates an MFA-verified session.
func (s *AuthService) VerifyMFACode(ctx context.Context, userID, code string, meta SessionMeta) (*session.Session, error) {
	user, err := s.VerifyTOTPForUser(ctx, userID, code)
	if err != nil {
		return nil, err
	}

	sess, err := s.CreateSession(ctx, user.ID, meta)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if err := s.sessionRepo.SetMFAVerifiedAt(ctx, sess.ID, now); err != nil {
		return nil, err
	}
	sess.MFAVerifiedAt = &now
	_ = s.userRepo.SetMFALastVerifiedAt(ctx, user.ID, now)
	return sess, nil
}

func hashMFAChallengeToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// issueMFAChallenge creates the short-lived token that binds the password step
// to the MFA step. Only its hash is persisted.
func (s *AuthService) issueMFAChallenge(ctx context.Context, userID string) (string, time.Time, error) {
	if s.mfaRepo == nil {
		return "", time.Time{}, ErrMFAUnavailable
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now()
	challenge := &mfa.Challenge{
		ID:        uuid.NewString(),
		UserID:    userID,
		TokenHash: hashMFAChallengeToken(token),
		ExpiresAt: now.Add(mfaChallengeTTL),
		CreatedAt: now,
	}
	if err := s.mfaRepo.CreateChallenge(ctx, challenge); err != nil {
		return "", time.Time{}, err
	}
	return token, challenge.ExpiresAt, nil
}

// VerifyMFAChallenge consumes a login challenge and creates the MFA-verified session.
func (s *AuthService) VerifyMFAChallenge(ctx context.Context, token, code string, meta SessionMeta) (*session.Session, *userdomain.User, error) {
	if s.mfaRepo == nil {
		return nil, nil, ErrMFAUnavailable
	}
	challenge, err := s.mfaRepo.GetChallengeByTokenHash(ctx, hashMFAChallengeToken(token))
	if err != nil {
		return nil, nil, application.ErrInvalidCredentials
	}
	if challenge.IsExpired() || challenge.IsConsumed() || challenge.Attempts >= mfaMaxAttempts {
		return nil, nil, application.ErrInvalidCredentials
	}

	user, err := s.VerifyTOTPForUser(ctx, challenge.UserID, code)
	if err != nil {
		_ = s.mfaRepo.IncrementChallengeAttempts(ctx, challenge.ID)
		return nil, nil, application.ErrInvalidCredentials
	}

	consumed, err := s.mfaRepo.ConsumeChallenge(ctx, challenge.ID, time.Now())
	if err != nil || !consumed {
		return nil, nil, application.ErrInvalidCredentials
	}

	sess, err := s.CreateSession(ctx, user.ID, meta)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	if err := s.sessionRepo.SetMFAVerifiedAt(ctx, sess.ID, now); err != nil {
		return nil, nil, err
	}
	sess.MFAVerifiedAt = &now
	_ = s.userRepo.SetMFALastVerifiedAt(ctx, user.ID, now)
	return sess, user, nil
}

// DisableMFA disables MFA and revokes the account's sessions and refresh tokens.
func (s *AuthService) DisableMFA(ctx context.Context, userID string) error {
	if err := s.userRepo.UpdateMFA(ctx, userID, "", "", false, nil); err != nil {
		return err
	}
	if err := s.LogoutAll(ctx, userID); err != nil {
		slog.Warn("failed to revoke sessions during MFA disable", "user_id", userID, "error", err)
	}
	if s.refreshTokenRepo != nil {
		if err := s.refreshTokenRepo.RevokeAllForUser(ctx, userID); err != nil {
			slog.Warn("failed to revoke refresh tokens during MFA disable", "user_id", userID, "error", err)
		}
	}
	return nil
}

// RegenerateBackupCodes replaces the stored hashes and returns the plaintext
// codes once. The caller must verify the TOTP/backup proof first.
func (s *AuthService) RegenerateBackupCodes(ctx context.Context, userID string) ([]string, error) {
	op, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !op.HasMFA() {
		return nil, application.ErrInvalidInput
	}

	codes, err := infraauth.GenerateBackupCodes(8)
	if err != nil {
		return nil, err
	}
	if err := s.userRepo.UpdateUserMFA(ctx, userID, op.MFASecret, op.MFASecretMAC, infraauth.HashBackupCodes(codes)); err != nil {
		return nil, err
	}
	return codes, nil
}

// VerifyBackupCode verifies and consumes one backup code.
func (s *AuthService) VerifyBackupCode(ctx context.Context, userID, code string) (bool, error) {
	op, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return false, err
	}
	if len(op.BackupCodes) == 0 {
		return false, nil
	}

	idx := infraauth.ValidateBackupCode(op.BackupCodes, code)
	if idx < 0 {
		return false, nil
	}

	remaining := infraauth.RemoveBackupCode(op.BackupCodes, idx)
	if err := s.userRepo.UpdateUserMFA(ctx, userID, op.MFASecret, op.MFASecretMAC, remaining); err != nil {
		return false, err
	}
	return true, nil
}
