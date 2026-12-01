package auth

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/devicestore"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/email_verification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/mfa"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/password_reset"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/refresh_token"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	infraSession "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/instancegrant"
)

// PasswordPolicy delegates to domain user package.
type PasswordPolicy = userdomain.PasswordPolicy

// DefaultPasswordPolicy delegates to domain user package.
var DefaultPasswordPolicy = userdomain.DefaultPasswordPolicy

// ValidatePassword delegates to domain user package.
var ValidatePassword = userdomain.ValidatePassword

// PasswordStrength delegates to domain user package.
var PasswordStrength = userdomain.Strength

// PasswordError delegates to domain user package.
type PasswordError = userdomain.PasswordError

// RefreshTokenRepository interface for refresh token operations.
type RefreshTokenRepository interface {
	Create(ctx context.Context, rt *refresh_token.RefreshToken) error
	FindByID(ctx context.Context, id string) (*refresh_token.RefreshToken, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*refresh_token.RefreshToken, error)
	Revoke(ctx context.Context, id string) error
	RevokeByTokenHash(ctx context.Context, tokenHash string) error
	RevokeAllForUser(ctx context.Context, userID string) error
	CleanupExpired(ctx context.Context, olderThan time.Duration) (int, error)
}

// SelectOrganizationResult contains the result of selecting an organization.
type SelectOrganizationResult struct {
	Session          *session.Session
	OrganizationID   string
	OrganizationName string
	Role             organization.OrganizationRole
}

// OrganizationInfo contains organization details for client response.
type OrganizationInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`

	// IsActive and Lifecycle describe the organisation's own state, not the member's.
	// A caller reading this list as "the organisations I can use" needs them: without
	// them every entry looks active, so a paused organisation is indistinguishable from
	// a running one until a request is refused.
	//
	// Lifecycle is placed before IsActive because fieldalignment wants the pointer-sized
	// string first; the two belong together either way.
	Lifecycle string `json:"lifecycle"`
	IsActive  bool   `json:"is_active"`
}

// AuthService handles authentication operations.
type AuthService struct {
	refreshTokenRepo  RefreshTokenRepository
	deviceRepo        device.Repository
	orgRepo           organization.OrganizationRepository
	invitationRepo    organization.InvitationRepository
	sessionRepo       session.Repository
	emailVerifyRepo   email_verification.Repository
	passwordResetRepo password_reset.Repository
	passwordHasher    PasswordHasher
	memberRepo        organization.MemberRepository
	userRepo          userdomain.Repository
	// instanceGrants is optional. When set it is the source of truth for the effective
	// instance role, because a grant carries an expiry that the stored column cannot.
	instanceGrants InstanceGrantStore
	// mfaRequirement is optional. When set, an organisation may require its members
	// to have enrolled MFA before it will issue them a session.
	mfaRequirement     MFARequirementSource
	jwtManager         *infraauth.JWTManager
	ldapConfig         *LDAPConfig
	deviceStore        devicestore.Store
	mfaRepo            mfa.Repository
	sessionManager     *infraSession.Manager
	logger             *slog.Logger
	sessionTTL         time.Duration
	refreshTokenExpiry time.Duration
}

// NewAuthService creates a new AuthService.
func NewAuthService(
	userRepo userdomain.Repository,
	sessionRepo session.Repository,
	emailVerifyRepo email_verification.Repository,
	passwordResetRepo password_reset.Repository,
	passwordHasher PasswordHasher,
	sessionTTL time.Duration,
) *AuthService {
	return &AuthService{
		userRepo:          userRepo,
		sessionRepo:       sessionRepo,
		emailVerifyRepo:   emailVerifyRepo,
		passwordResetRepo: passwordResetRepo,
		passwordHasher:    passwordHasher,
		sessionTTL:        sessionTTL,
		deviceStore:       NewDeviceStore(),
	}
}

// NewAuthServiceWithRefresh creates a new AuthService with refresh token support.
func NewAuthServiceWithRefresh(
	userRepo userdomain.Repository,
	sessionRepo session.Repository,
	emailVerifyRepo email_verification.Repository,
	passwordResetRepo password_reset.Repository,
	passwordHasher PasswordHasher,
	sessionTTL time.Duration,
	refreshTokenRepo RefreshTokenRepository,
	refreshTokenExpiry time.Duration,
	jwtManager *infraauth.JWTManager,
	ldapConfig *LDAPConfig,
) *AuthService {
	return &AuthService{
		userRepo:           userRepo,
		sessionRepo:        sessionRepo,
		emailVerifyRepo:    emailVerifyRepo,
		passwordResetRepo:  passwordResetRepo,
		passwordHasher:     passwordHasher,
		sessionTTL:         sessionTTL,
		refreshTokenRepo:   refreshTokenRepo,
		refreshTokenExpiry: refreshTokenExpiry,
		jwtManager:         jwtManager,
		ldapConfig:         ldapConfig,
		deviceStore:        NewDeviceStore(),
	}
}

// SetLDAPConfig sets the LDAP configuration for the auth service.
func (s *AuthService) SetLDAPConfig(cfg *LDAPConfig) {
	s.ldapConfig = cfg
}

// SetJWTManager sets the JWT manager for the auth service.
func (s *AuthService) SetJWTManager(jwtManager *infraauth.JWTManager) {
	s.jwtManager = jwtManager
}

// SetSessionManager sets the session manager for the auth service.
func (s *AuthService) SetSessionManager(sessionManager *infraSession.Manager) {
	s.sessionManager = sessionManager
}

// SetInvitationRepository sets the invitation repository for user deletion flow.
func (s *AuthService) SetInvitationRepository(invitationRepo organization.InvitationRepository) {
	s.invitationRepo = invitationRepo
}

// SetMFARepository sets the pending-enrollment and challenge store.
func (s *AuthService) SetMFARepository(repo mfa.Repository) {
	s.mfaRepo = repo
}

// SetDeviceRepository sets the device repository for user deletion flow.
func (s *AuthService) SetDeviceRepository(deviceRepo device.Repository) {
	s.deviceRepo = deviceRepo
}

// SetMemberRepository sets the member repository for organization membership checks.
func (s *AuthService) SetMemberRepository(memberRepo organization.MemberRepository) {
	s.memberRepo = memberRepo
}

// SetOrganizationRepository sets the organization repository.
func (s *AuthService) SetOrganizationRepository(orgRepo organization.OrganizationRepository) {
	s.orgRepo = orgRepo
}

// SetLogger sets the logger for the auth service.
func (s *AuthService) SetLogger(logger *slog.Logger) {
	s.logger = logger
}

// GetSessionManager returns the session manager.
func (s *AuthService) GetSessionManager() *infraSession.Manager {
	return s.sessionManager
}

// ResolveOrganizationForUser resolves the appropriate organization for a user.
// Priority: LastOrganizationID (if valid) > Single org > Multiple orgs (require selection).
//
// Returns:.
// - orgID, orgName, nil: Single org or auto-selected org.
// - "", "", ErrNoOrganization: No memberships.
// - "", "", ErrOrgSelectionRequired: Multiple orgs require selection.
func (s *AuthService) ResolveOrganizationForUser(ctx context.Context, user *userdomain.User) (string, string, error) {
	// Load memberships if not already loaded.
	if len(user.Memberships) == 0 && s.memberRepo != nil {
		members, err := s.memberRepo.ListByUser(ctx, user.ID)
		if err != nil {
			return "", "", err
		}
		user.Memberships = members
	}

	// Filter to active memberships only.
	var activeMemberships []*organization.OrganizationMember
	for _, m := range user.Memberships {
		if m.IsActive() {
			activeMemberships = append(activeMemberships, m)
		}
	}

	if len(activeMemberships) == 0 {
		return "", "", application.ErrNoOrganization
	}

	// Single active org - auto-select.
	if len(activeMemberships) == 1 {
		m := activeMemberships[0]
		orgName := m.OrganizationID
		if s.orgRepo != nil {
			if org, err := s.orgRepo.FindByID(ctx, m.OrganizationID); err == nil {
				orgName = org.Name
			}
		}
		return m.OrganizationID, orgName, nil
	}

	// Multiple active orgs - check LastOrganizationID first.
	if user.LastOrganizationID != "" {
		// Check if LastOrganizationID is still a valid active membership.
		for _, m := range activeMemberships {
			if m.OrganizationID == user.LastOrganizationID {
				orgName := m.OrganizationID
				if s.orgRepo != nil {
					if org, err := s.orgRepo.FindByID(ctx, m.OrganizationID); err == nil {
						orgName = org.Name
					}
				}
				return m.OrganizationID, orgName, nil
			}
		}
	}

	// Multiple orgs, no valid last org - require selection.
	return "", "", application.ErrOrgSelectionRequired
}

// SelectOrganization switches the session's organization context to the specified organization.
// This allows users with multiple organization memberships to switch between them.
// Also updates the user's LastOrganizationID for auto-selection on next login.
func (s *AuthService) SelectOrganization(ctx context.Context, userID, sessionID, organizationID string) (*SelectOrganizationResult, error) {
	// Validate user has membership in the target organization.
	member, err := s.ValidateOrganizationMembership(ctx, userID, organizationID)
	if err != nil {
		return nil, err
	}

	// Verify the session belongs to this user.
	sess, err := s.sessionRepo.FindByID(ctx, sessionID)
	if err != nil {
		return nil, application.ErrUnauthorized
	}
	if sess.UserID != userID {
		return nil, application.ErrUnauthorized
	}

	// Update session with new organization.
	if err := s.sessionRepo.UpdateOrganizationID(ctx, sessionID, organizationID); err != nil {
		return nil, err
	}

	// Update user's LastOrganizationID for auto-selection on next login.

	if s.userRepo != nil {
		user, err := s.userRepo.FindByID(ctx, userID)
		if err == nil && user != nil {
			user.LastOrganizationID = organizationID
			if err := s.userRepo.Update(ctx, user); err != nil {
				s.logger.Warn("failed to update operator LastOrganizationID",
					"userID", userID,
					"organizationID", organizationID,
					"error", err)
			}
		}
	}

	// Get organization name.
	orgName := organizationID
	if s.orgRepo != nil {
		if org, err := s.orgRepo.FindByID(ctx, organizationID); err == nil {
			orgName = org.Name
		}
	}

	// Update session object for return.
	sess.SelectedOrganizationID = organizationID

	return &SelectOrganizationResult{
		Session:          sess,
		OrganizationID:   organizationID,
		OrganizationName: orgName,
		Role:             member.Role,
	}, nil
}

// ValidateOrganizationMembership checks if a user is a member of an organization.
func (s *AuthService) ValidateOrganizationMembership(ctx context.Context, userID, orgID string) (*organization.OrganizationMember, error) {
	if s.memberRepo == nil {
		return nil, application.ErrForbidden
	}

	member, err := s.memberRepo.FindByUserAndOrg(ctx, userID, orgID)
	if err != nil {
		if err == organization.ErrMemberNotFound {
			return nil, application.ErrForbidden
		}
		return nil, err
	}

	if !member.IsActive() {
		return nil, application.ErrForbidden
	}

	return member, nil
}

// GetUserOrganizations returns all organizations for a user with their roles.
func (s *AuthService) GetUserOrganizations(ctx context.Context, user *userdomain.User) ([]OrganizationInfo, error) {
	// Load memberships if not already loaded.
	if len(user.Memberships) == 0 && s.memberRepo != nil {
		members, err := s.memberRepo.ListByUser(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		user.Memberships = members
	}

	var result []OrganizationInfo
	for _, m := range user.Memberships {
		if !m.IsActive() {
			continue
		}

		orgInfo := OrganizationInfo{
			ID:   m.OrganizationID,
			Role: string(m.Role),
		}

		// Get org name if repo available.
		if s.orgRepo != nil {
			org, err := s.orgRepo.FindByID(ctx, m.OrganizationID)
			if err != nil {
				// The membership outlived its organisation. Emitting an entry with no
				// name is worse than emitting nothing: the console cannot title it,
				// cannot resolve permissions in it, and shows a ghost the person
				// cannot act on. There is no organisation there, so skip it.
				continue
			}

			// A paused or deleted organisation is not offered for selection. It is
			// excluded on the server, not hidden by the client, so a browser
			// is never told to place a session on it.
			if !org.IsActive() {
				continue
			}

			orgInfo.Name = org.Name
			orgInfo.IsActive = org.IsActive()
			orgInfo.Lifecycle = string(org.Lifecycle)
		}

		result = append(result, orgInfo)
	}

	return result, nil
}

// InstanceGrantStore is the slice of the grant repository the service uses.
//
// An interface rather than the concrete repository so a test can assert on what was recorded:
// the expiry of a just-in-time grant is the property that matters, and it is invisible from
// the outside.
type InstanceGrantStore interface {
	Create(ctx context.Context, g *instancegrant.Grant) error
	RevokeAllLiveForUser(ctx context.Context, userID, revokedBy string, at time.Time) error
	EffectiveRole(ctx context.Context, userID string) (permission.InstanceRole, error)
	CountAdmins(ctx context.Context) (int, error)
}

// SetInstanceGrantRepository attaches the grant store. It is optional: without it the service
// falls back to the stored role column, which keeps a deployment that has never used grants
// behaving exactly as before.
func (s *AuthService) SetInstanceGrantRepository(repo InstanceGrantStore) {
	s.instanceGrants = repo
}

// MFARequirementSource supplies an organisation's MFA policy. Declared as an
// interface so this package does not import application/organization, which
// already imports it.
type MFARequirementSource interface {
	// MFARequired reports whether the organisation requires members to enrol MFA.
	MFARequired(ctx context.Context, orgID string) (bool, error)
}

// SetMFARequirementSource attaches the organisation MFA policy reader. It is
// optional: without it no organisation can require MFA, which is today's
// behaviour.
func (s *AuthService) SetMFARequirementSource(source MFARequirementSource) {
	s.mfaRequirement = source
}

// requiresMFAInOrg reports whether the organisation requires MFA and the user has
// not enrolled it. A read error fails closed: a policy that cannot be read must
// not silently admit an un-enrolled member into a protected organisation.
func (s *AuthService) requiresMFAInOrg(ctx context.Context, user *userdomain.User, orgID string) bool {
	if s.mfaRequirement == nil || orgID == "" || user.HasMFA() {
		return false
	}

	required, err := s.mfaRequirement.MFARequired(ctx, orgID)
	if err != nil {
		s.logger.Warn("failed to read organisation MFA policy; denying session",
			"userID", user.ID, "orgID", orgID, "error", err)

		return true
	}

	return required
}

// RequiresMFAForOrg reports whether the organisation's MFA policy applies to
// this user and they have not enrolled. It is the same predicate that withholds
// the organisation at login, exported so route middleware can refuse an
// organisation surface for a session that predates a policy change.
func (s *AuthService) RequiresMFAForOrg(ctx context.Context, user *userdomain.User, orgID string) bool {
	return s.requiresMFAInOrg(ctx, user, orgID)
}

// SoleOrganizationIDByEmail returns the id of the single organisation the address
// belongs to, or "" when the address is unknown or belongs to zero or several.
//
// The "several" case returns "" deliberately: a per-organisation policy looked up
// before authentication must not let a caller tell one account from another by
// observing which threshold applies.
func (s *AuthService) SoleOrganizationIDByEmail(ctx context.Context, email string) string {
	if s.userRepo == nil || s.memberRepo == nil || email == "" {
		return ""
	}

	user, err := s.userRepo.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || user == nil {
		return ""
	}

	members, err := s.memberRepo.ListByUser(ctx, user.ID)
	if err != nil {
		return ""
	}

	var sole string

	count := 0

	for _, m := range members {
		if !m.IsActive() {
			continue
		}

		count++
		sole = m.OrganizationID
	}

	if count != 1 {
		return ""
	}

	return sole
}
