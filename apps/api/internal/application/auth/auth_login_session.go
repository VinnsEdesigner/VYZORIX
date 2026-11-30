package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
)

// buildLoginResponse builds a LoginResponse with organization info.
//
// blockedOrg is the organisation the session was withheld from because its MFA
// policy applies. When it is set, selected_organization is reported as nil: the
// session is not in that organisation, so reporting it as selected would tell the
// client to render an organisation the server will refuse.
func (s *AuthService) buildLoginResponse(user *userdomain.User, blockedOrg string) *dto.LoginResponse {
	// Get user's organizations.
	orgs, err := s.GetUserOrganizations(context.Background(), user)
	if err != nil {
		// If we can't get organizations, indicate org selection is needed.
		return &dto.LoginResponse{
			UserID:               user.ID,
			Email:                user.Email,
			Name:                 user.Name,
			MFAEnabled:            user.MFAEnabled,
			MFAEnrollmentRequired: NeedsMFAEnrollment(user),
			NeedsOrganization:    true,
			Organizations:        nil,
			LastOrganizationID:   user.LastOrganizationID,
			SelectedOrganization: nil,
		}
	}

	// Determine if organization selection is required:.
	// - 0 memberships: needs organization (create/join).
	// - Multiple memberships without valid selected org: needs selection.
	needsOrg := len(orgs) == 0

	// Convert to dto.OrganizationInfo.
	dtoOrgs := make([]dto.OrganizationInfo, len(orgs))
	var selectedOrg *dto.OrganizationInfo
	for i, org := range orgs {
		dtoOrgs[i] = dto.OrganizationInfo{
			ID:   org.ID,
			Name: org.Name,
			Role: org.Role,
		}
		if org.ID == user.LastOrganizationID {
			selectedOrg = &dtoOrgs[i]
		}
	}

	// If LastOrganizationID is set but not found in active orgs,.
	// user has multiple orgs but the last one is invalid - needs selection.
	if user.LastOrganizationID != "" && selectedOrg == nil && len(orgs) > 1 {
		needsOrg = true
	}

	// If multiple orgs exist but none is selected, needs organization selection.
	if !needsOrg && len(orgs) > 1 && selectedOrg == nil {
		needsOrg = true
	}

	// A session withheld for MFA policy is not in any organisation, so it must not
	// report one as selected even though LastOrganizationID still names it.
	if blockedOrg != "" && selectedOrg != nil && selectedOrg.ID == blockedOrg {
		selectedOrg = nil
	}

	return &dto.LoginResponse{
		UserID:               user.ID,
		Email:                user.Email,
		Name:                 user.Name,
		MFAEnabled:            user.MFAEnabled,
			MFAEnrollmentRequired: NeedsMFAEnrollment(user),
		NeedsOrganization:    needsOrg,
		Organizations:        dtoOrgs,
		LastOrganizationID:   user.LastOrganizationID,
		SelectedOrganization: selectedOrg,
		MFAPolicyBlockedOrg:  blockedOrg,
	}
}

func (s *AuthService) attachMFAChallenge(ctx context.Context, userID string, resp *dto.LoginResponse) error {
	token, expiresAt, err := s.issueMFAChallenge(ctx, userID)
	if err != nil {
		return err
	}
	resp.MFAChallengeToken = token
	resp.MFAChallengeExpiresAt = expiresAt.UnixMilli()
	return nil
}

func (s *AuthService) attachMFAChallengeTokens(ctx context.Context, userID string, resp *dto.LoginWithTokensResponse) error {
	token, expiresAt, err := s.issueMFAChallenge(ctx, userID)
	if err != nil {
		return err
	}
	resp.MFAChallengeToken = token
	resp.MFAChallengeExpiresAt = expiresAt.UnixMilli()
	return nil
}

// Login authenticates a user and creates a session.
func (s *AuthService) Login(ctx context.Context, req *dto.LoginRequest, meta SessionMeta) (*dto.LoginResponse, *session.Session, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, userdomain.ErrNotFound) {
			// Perform fake password hash to mitigate timing attacks.
			fakeHash := "$argon2id$v=19$m=65536,t=3,p=4$YWRkcmVzc2FsdA$ZmFrZWhhc2hmb3J0aW1pbmdhdHRhY2tz"
			_ = s.passwordHasher.Verify(req.Password, fakeHash)
			return nil, nil, application.ErrInvalidCredentials
		}
		return nil, nil, err
	}

	// Prevent nil pointer dereference if FindByEmail returns (nil, nil).
	if user == nil {
		// Perform fake password hash to mitigate timing attacks.
		fakeHash := "$argon2id$v=19$m=65536,t=3,p=4$YWRkcmVzc2FsdA$ZmFrZWhhc2hmb3J0aW1pbmdhdHRhY2tz"
		_ = s.passwordHasher.Verify(req.Password, fakeHash)
		return nil, nil, application.ErrInvalidCredentials
	}

	if user.PasswordHash == "" {
		return nil, nil, application.ErrInvalidCredentials
	}

	if user.Disabled {
		return nil, nil, application.ErrUserDisabled
	}

	// Verify password with proper error handling.
	if err = s.passwordHasher.Verify(req.Password, user.PasswordHash); err != nil {
		// Only return ErrInvalidCredentials for wrong password.
		// For other crypto errors, still return generic error to prevent info leak.
		if err.Error() == "crypto/bcrypt: hashedPassword is not the hash of the given password" ||
			err.Error() == "crypto/scrypt: password hash does not match" ||
			err.Error() == "crypto/argon2: invalid hash" {
			return nil, nil, application.ErrInvalidCredentials
		}
		return nil, nil, application.ErrInvalidCredentials
	}

	// If MFA is required for this user, enforce it.
	if user.MFARequired || user.HasMFA() {
		resp := s.buildLoginResponse(user, "")
		resp.MFAEnabled = true
		if err := s.attachMFAChallenge(ctx, user.ID, resp); err != nil {
			return nil, nil, err
		}
		return resp, nil, application.ErrMFARequired
	}

	sess, err := s.CreateSession(ctx, user.ID, meta)
	if err != nil {
		return nil, nil, err
	}

	// Auto-resolve and set organization for the session.
	// This enables single-org and last-used-org auto-selection.
	blockedOrg := s.resolveAndSetOrganization(ctx, user, sess)

	return s.buildLoginResponse(user, blockedOrg), sess, nil
}

// resolveAndSetOrganization resolves the organization for a user and sets it on the session.
// It uses LastOrganizationID if valid, otherwise auto-selects single org.
//
// When the organisation requires MFA and the user has not enrolled it, the
// session is left without an organisation rather than placed into one it is not
// entitled to. The caller sees an unselected session and the client routes the
// person to enrolment; the alternative — refusing the whole login — would strand
// a user who is a member of several organisations, only one of which requires MFA.
func (s *AuthService) resolveAndSetOrganization(ctx context.Context, user *userdomain.User, sess *session.Session) string {
	orgID, _, err := s.ResolveOrganizationForUser(ctx, user)
	if err != nil {
		// No organization or selection required - do not set anything on session.
		return ""
	}

	if s.requiresMFAInOrg(ctx, user, orgID) {
		s.logger.Info("session left without organisation: MFA required by policy",
			"userID", user.ID, "orgID", orgID)

		return orgID
	}

	// Valid org found - set on session and update LastOrganizationID.
	sess.SelectedOrganizationID = orgID
	_ = s.sessionRepo.UpdateOrganizationID(ctx, sess.ID, orgID)

	// Also update users LastOrganizationID for persistence.
	if s.userRepo != nil && user.LastOrganizationID != orgID {
		user.LastOrganizationID = orgID
		if err := s.userRepo.Update(ctx, user); err != nil {
			s.logger.Warn("failed to update operator LastOrganizationID", "userID", user.ID, "error", err)
		}
	}

	return ""
}

// LoginWithTokens authenticates a user and returns tokens for API clients.
// This method is used for non-browser clients that need JWT access tokens and refresh tokens.
func (s *AuthService) LoginWithTokens(ctx context.Context, req *dto.LoginRequest, meta SessionMeta) (*dto.LoginWithTokensResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, userdomain.ErrNotFound) {
			// Perform fake password hash to mitigate timing attacks.
			fakeHash := "$argon2id$v=19$m=65536,t=3,p=4$YWRkcmVzc2FsdA$ZmFrZWhhc2hmb3J0aW1pbmdhdHRhY2tz"
			_ = s.passwordHasher.Verify(req.Password, fakeHash)
			return nil, application.ErrInvalidCredentials
		}
		return nil, err
	}

	if user == nil {
		// Perform fake password hash to mitigate timing attacks.
		fakeHash := "$argon2id$v=19$m=65536,t=3,p=4$YWRkcmVzc2FsdA$ZmFrZWhhc2hmb3J0aW1pbmdhdHRhY2tz"
		_ = s.passwordHasher.Verify(req.Password, fakeHash)
		return nil, application.ErrInvalidCredentials
	}

	if user.PasswordHash == "" {
		return nil, application.ErrInvalidCredentials
	}

	if err = s.passwordHasher.Verify(req.Password, user.PasswordHash); err != nil {
		if err.Error() == "crypto/bcrypt: hashedPassword is not the hash of the given password" ||
			err.Error() == "crypto/scrypt: password hash does not match" ||
			err.Error() == "crypto/argon2: invalid hash" {
			return nil, application.ErrInvalidCredentials
		}
		return nil, application.ErrInvalidCredentials
	}

	// If MFA is required, return partial response indicating MFA is needed.
	if user.MFARequired || user.HasMFA() {
		resp := s.buildLoginWithTokensResponse(user)
		resp.MFAEnabled = true
		if err := s.attachMFAChallengeTokens(ctx, user.ID, resp); err != nil {
			return nil, err
		}
		return resp, application.ErrMFARequired
	}

	// Create session.
	sess, err := s.CreateSession(ctx, user.ID, meta)
	if err != nil {
		return nil, err
	}

	// Generate JWT access token.
	var accessToken string
	var expiresAt int64
	if s.jwtManager != nil {
		accessToken, _, err = s.jwtManager.Generate(user.ID, user.Email, user.Name, "")
		if err != nil {
			return nil, err
		}
		expiresAt = time.Now().Add(15 * time.Minute).Unix()
	}

	// Issue refresh token.
	var refreshTokenVal string
	if s.refreshTokenRepo != nil {
		refreshTokenVal, err = s.IssueRefreshToken(ctx, user.ID, sess.ID)
		if err != nil {
			return nil, err
		}
	}

	// Auto-resolve and set organization for the session.
	// This enables single-org and last-used-org auto-selection.
	blockedOrg := s.resolveAndSetOrganization(ctx, user, sess)

	resp := s.buildLoginWithTokensResponse(user)
	resp.MFAPolicyBlockedOrg = blockedOrg
	resp.AccessToken = accessToken
	resp.RefreshToken = refreshTokenVal
	resp.ExpiresAt = expiresAt
	resp.SessionID = sess.ID
	resp.SigningKey = sess.SigningKey
	return resp, nil
}

// buildLoginWithTokensResponse builds a LoginWithTokensResponse with organization info.
func (s *AuthService) buildLoginWithTokensResponse(user *userdomain.User) *dto.LoginWithTokensResponse {
	// Get user's organizations.
	orgs, err := s.GetUserOrganizations(context.Background(), user)
	if err != nil {
		// If we can't get organizations, indicate org selection is needed.
		return &dto.LoginWithTokensResponse{
			UserID:               user.ID,
			Email:                user.Email,
			Name:                 user.Name,
			MFAEnabled:            user.MFAEnabled,
			MFAEnrollmentRequired: NeedsMFAEnrollment(user),
			NeedsOrganization:    true,
			Organizations:        nil,
			LastOrganizationID:   user.LastOrganizationID,
			SelectedOrganization: nil,
		}
	}

	// Determine if organization selection is required:.
	// - 0 memberships: needs organization (create/join).
	// - Multiple memberships without valid selected org: needs selection.
	needsOrg := len(orgs) == 0

	// Convert to dto.OrganizationInfo.
	dtoOrgs := make([]dto.OrganizationInfo, len(orgs))
	var selectedOrg *dto.OrganizationInfo
	for i, org := range orgs {
		dtoOrgs[i] = dto.OrganizationInfo{
			ID:   org.ID,
			Name: org.Name,
			Role: org.Role,
		}
		if org.ID == user.LastOrganizationID {
			selectedOrg = &dtoOrgs[i]
		}
	}

	// If LastOrganizationID is set but not found in active orgs,.
	// user has multiple orgs but the last one is invalid - needs selection.
	if user.LastOrganizationID != "" && selectedOrg == nil && len(orgs) > 1 {
		needsOrg = true
	}

	// If multiple orgs exist but none is selected, needs organization selection.
	if !needsOrg && len(orgs) > 1 && selectedOrg == nil {
		needsOrg = true
	}

	return &dto.LoginWithTokensResponse{
		UserID:               user.ID,
		Email:                user.Email,
		Name:                 user.Name,
		MFAEnabled:            user.MFAEnabled,
			MFAEnrollmentRequired: NeedsMFAEnrollment(user),
		NeedsOrganization:    needsOrg,
		Organizations:        dtoOrgs,
		LastOrganizationID:   user.LastOrganizationID,
		SelectedOrganization: selectedOrg,
	}
}

// Register creates a new user.
func (s *AuthService) Register(ctx context.Context, req *dto.RegisterRequest, validatePassword bool) (*dto.RegisterResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.Name)

	if validatePassword {
		if err := ValidatePassword(req.Password, DefaultPasswordPolicy); err != nil {
			return nil, fmt.Errorf("%w: %v", application.ErrInvalidInput, err)
		}
		// Check if password was found in known data breaches.
		breached, breachErr := infraauth.CheckPasswordBreached(req.Password)
		if breached {
			if breachErr != nil && errors.Is(breachErr, infraauth.ErrBreachCheckFailed) {
				return nil, application.ErrBreachCheckUnavailable
			}
			return nil, application.ErrPasswordBreached
		}
	}

	existing, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil && err != userdomain.ErrNotFound {
		return nil, err
	}

	if existing != nil {
		return nil, application.ErrUserExists
	}

	hash, err := s.passwordHasher.Hash(req.Password)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	id := shared.GenerateID()

	user := &userdomain.User{
		ID:            id,
		Email:         email,
		Name:          name,
		PasswordHash:  hash,
		CreatedAt:     now,
		UpdatedAt:     now,
		EmailVerified: false,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		// Handle race condition: if UNIQUE constraint fails due to concurrent registration,.
		// return ErrUserExists instead of opaque database error.
		if errors.Is(err, userdomain.ErrEmailExists) {
			return nil, application.ErrUserExists
		}
		return nil, err
	}

	return &dto.RegisterResponse{
		UserID: id,
		Email:  email,
		Name:   name,
	}, nil
}

// RegisterAsSuperAdmin registers the first user as super admin.
func (s *AuthService) RegisterAsSuperAdmin(ctx context.Context, req *dto.RegisterRequest) (*dto.RegisterResponse, error) {
	if err := ValidatePassword(req.Password, DefaultPasswordPolicy); err != nil {
		return nil, fmt.Errorf("%w: %v", application.ErrInvalidInput, err)
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.Name)

	count, err := s.userRepo.Count(ctx)
	if err != nil {
		return nil, err
	}

	if count > 0 {
		return nil, application.ErrForbidden
	}

	hash, err := s.passwordHasher.Hash(req.Password)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	id := shared.GenerateID()

	user := &userdomain.User{
		ID:            id,
		Email:         email,
		Name:          name,
		PasswordHash:  hash,
		CreatedAt:     now,
		UpdatedAt:     now,
		EmailVerified: true,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	return &dto.RegisterResponse{
		UserID: id,
		Email:  email,
		Name:   name,
	}, nil
}

// SessionMeta carries request-derived metadata stamped onto a new session. The
// profile page shows the current session's IP address and browser, so the values
// must be captured where the request is available (the handler) and stored on the
// session row — CreateSession itself has no access to the HTTP request.
type SessionMeta struct {
	IPAddress string
	UserAgent string
}

// CreateSession creates a new session for a user.
// If the user has reached their max concurrent sessions limit,
// the oldest session is revoked before creating a new one.
func (s *AuthService) CreateSession(ctx context.Context, userID string, meta SessionMeta) (*session.Session, error) {
	// Get user security settings for session limit.
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// A disabled account must not be issued a session on ANY login path. The
	// per-path checks would each have to remember this; enforcing it here means
	// password login, token login, MFA completion and device recognition all
	// inherit it from one place.
	if user.Disabled {
		return nil, application.ErrUserDisabled
	}

	maxSessions := 5 // default.
	settings := user.SecuritySettings
	if settings.MaxConcurrentSessions > 0 {
		maxSessions = settings.MaxConcurrentSessions
	}

	// Count active sessions.
	activeSessions, err := s.sessionRepo.ListActiveByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	// If at limit, revoke the oldest session before creating a new one.
	if len(activeSessions) >= maxSessions {
		oldest := activeSessions[0]
		if err := s.sessionRepo.AddSessionRevocation(ctx, oldest.ID, "max_sessions_reached"); err != nil {
			return nil, fmt.Errorf("failed to revoke oldest session: %w", err)
		}
		if err := s.sessionRepo.Delete(ctx, oldest.ID); err != nil {
			return nil, fmt.Errorf("failed to delete oldest session: %w", err)
		}
	}

	now := time.Now()
	id := shared.GenerateID()

	// Generate a per-session HMAC signing key (32 random bytes, hex-encoded).
	// The browser client receives this key on login and uses it to sign every.
	// subsequent request. The server verifies the signature to confirm the.
	// request originated from the authenticated client.
	signingKeyBytes := make([]byte, 32)
	if _, err := rand.Read(signingKeyBytes); err != nil {
		return nil, fmt.Errorf("failed to generate signing key: %w", err)
	}
	signingKey := hex.EncodeToString(signingKeyBytes)

	sess := &session.Session{
		ID:         id,
		UserID:     userID,
		CreatedAt:  now,
		ExpiresAt:  now.Add(s.sessionTTL),
		SigningKey: signingKey,
		IPAddress:  meta.IPAddress,
		UserAgent:  meta.UserAgent,
	}

	if err := s.sessionRepo.Create(ctx, sess); err != nil {
		return nil, err
	}

	// Stamp the login time. Best-effort: a failed timestamp write must not fail
	// an otherwise valid login, so the error is logged and swallowed.
	if err := s.userRepo.RecordLogin(ctx, userID, now); err != nil && s.logger != nil {
		s.logger.Warn("failed to record last login", "user_id", userID, "error", err)
	}

	return sess, nil
}

// BackfillSessionMeta fills in a session's IP address and user agent when they
// are missing. Sessions created before those fields were captured have neither,
// so the profile page would show blanks until the user logged in again. The
// values come from the request that is touching the session, which is a good
// enough stand-in for the original login request (same client, same network in
// practice). Best-effort: a failure must not break the request, so the error is
// logged and swallowed.
func (s *AuthService) BackfillSessionMeta(ctx context.Context, sess *session.Session, ipAddress, userAgent string) {
	if sess == nil || s.sessionRepo == nil {
		return
	}
	if sess.IPAddress != "" && sess.UserAgent != "" {
		return
	}
	if ipAddress == "" && userAgent == "" {
		return
	}
	if err := s.sessionRepo.UpdateSessionMeta(ctx, sess.ID, ipAddress, userAgent); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to backfill session metadata", "session_id", sess.ID, "error", err)
		}
		return
	}
	// Keep the in-request copy in step so a handler reading it in this same
	// request (the profile page) sees the values it just wrote.
	sess.IPAddress = ipAddress
	sess.UserAgent = userAgent
}

// Logout destroys a session and revokes associated refresh tokens.

func (s *AuthService) Logout(ctx context.Context, sessionID string) error {
	// Get user ID before deleting session for refresh token revocation.
	var userID string
	if sess, err := s.sessionRepo.FindByID(ctx, sessionID); err == nil && sess != nil {
		userID = sess.UserID
	}

	// Add to revocation list for audit - log error but continue.
	if err := s.sessionRepo.AddSessionRevocation(ctx, sessionID, "operator_logout"); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to add session revocation during logout",
				"sessionID", sessionID,
				"error", err)
		}
	}

	// Delete the session.
	if err := s.sessionRepo.Delete(ctx, sessionID); err != nil {
		return err
	}

	// Return error if revocation fails to ensure session is fully invalidated.
	if userID != "" {
		if err := s.RevokeAllRefreshTokens(ctx, userID); err != nil {
			if s.logger != nil {
				s.logger.Error("failed to revoke refresh tokens during logout - session may persist",
					"userID", userID,
					"error", err)
			}
			return fmt.Errorf("logout incomplete: failed to revoke refresh tokens: %w", err)
		}
	}

	return nil
}

// LogoutAll destroys all sessions for a user.

func (s *AuthService) LogoutAll(ctx context.Context, userID string) error {
	if err := s.sessionRepo.RevokeAllUserSessions(ctx, userID); err != nil {
		return err
	}

	if err := s.RevokeAllRefreshTokens(ctx, userID); err != nil {
		if s.logger != nil {
			s.logger.Error("failed to revoke refresh tokens during logout all - sessions may persist",
				"userID", userID,
				"error", err)
		}
		return fmt.Errorf("logout incomplete: failed to revoke refresh tokens: %w", err)
	}
	return nil
}

// GetUser retrieves a user by ID.
func (s *AuthService) GetUser(ctx context.Context, id string) (*userdomain.User, error) {
	return s.userRepo.FindByID(ctx, id)
}

// GetUserByEmail retrieves a user by email.
func (s *AuthService) GetUserByEmail(ctx context.Context, email string) (*userdomain.User, error) {
	return s.userRepo.FindByEmail(ctx, email)
}

// GetSession retrieves a session by ID.
func (s *AuthService) GetSession(ctx context.Context, id string) (*session.Session, error) {
	return s.sessionRepo.FindByID(ctx, id)
}

// ValidateSession validates a session and returns the user.
// It checks expiration, revocation status, and MFA requirements.
// It also loads memberships so that userdomain.GetMembership() works correctly.
func (s *AuthService) ValidateSession(ctx context.Context, sessionID string) (*session.Session, *userdomain.User, error) {
	sess, err := s.sessionRepo.FindByID(ctx, sessionID)
	if err != nil {
		if err == session.ErrNotFound {
			return nil, nil, application.ErrUnauthorized
		}
		return nil, nil, err
	}

	// Check if session is expired.
	if sess.IsExpired() {
		// Clean up expired session.
		_ = s.sessionRepo.Delete(ctx, sessionID)
		return nil, nil, application.ErrTokenExpired
	}

	// Check if session has been revoked (server-side logout).
	revoked, err := s.sessionRepo.IsSessionRevoked(ctx, sessionID)
	if err != nil {
		return nil, nil, err
	}

	if revoked {
		return nil, nil, application.ErrUnauthorized
	}

	user, err := s.userRepo.FindByID(ctx, sess.UserID)
	if err != nil {
		return nil, nil, err
	}

	// A disabled account must not keep a live session.
	if user.Disabled {
		_ = s.sessionRepo.Delete(ctx, sessionID)
		return nil, nil, application.ErrUserDisabled
	}

	// MFA enforcement: If user has MFA enabled and MFA was enabled at a specific time,.
	// reject sessions that were not MFA-verified after MFA was enabled.
	// This prevents pre-MFA sessions from bypassing MFA requirements.
	if user.MFAEnabled && user.MFAEnabledAt != nil {
		// Session must have been MFA-verified after MFA was enabled.
		if sess.MFAVerifiedAt == nil || sess.MFAVerifiedAt.Before(*user.MFAEnabledAt) {
			// Clean up the session and require re-authentication with MFA.
			_ = s.sessionRepo.Delete(ctx, sessionID)
			return nil, nil, application.ErrUnauthorized
		}
	}

	// Load memberships so that userdomain.GetMembership() works correctly.
	if s.memberRepo != nil {
		memberships, err := s.memberRepo.ListByUser(ctx, user.ID)
		if err != nil {
			return nil, nil, err
		}
		user.Memberships = memberships
	}

	return sess, user, nil
}

// ChangePassword changes a user's password.
func (s *AuthService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if verifyErr := s.passwordHasher.Verify(oldPassword, user.PasswordHash); verifyErr != nil {
		return application.ErrInvalidCredentials
	}

	if validateErr := ValidatePassword(newPassword, DefaultPasswordPolicy); validateErr != nil {
		return fmt.Errorf("%w: %v", application.ErrInvalidInput, validateErr)
	}

	hash, err := s.passwordHasher.Hash(newPassword)
	if err != nil {
		return err
	}

	user.PasswordHash = hash
	user.UpdatedAt = time.Now()

	if err := s.userRepo.Update(ctx, user); err != nil {
		return err
	}

	// Invalidate all sessions and refresh tokens for security.
	_ = s.LogoutAll(ctx, userID)
	_ = s.RevokeAllRefreshTokens(ctx, userID)

	return nil
}
