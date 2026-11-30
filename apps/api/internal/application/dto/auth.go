package dto

import "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"

// LoginRequest represents a login request.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// OrganizationInfo represents an organization with the user's role in it.
type OrganizationInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// LoginResponse represents a login response.
type LoginResponse struct {
	SelectedOrganization *OrganizationInfo  `json:"selected_organization,omitempty"`
	UserID               string             `json:"user_id"`
	Email                string             `json:"email"`
	Name                 string             `json:"name"`
	LastOrganizationID   string             `json:"last_organization_id,omitempty"`
	SigningKey           string             `json:"signing_key"`
	MFAPolicyBlockedOrg  string             `json:"mfa_policy_blocked_org,omitempty"`
	Organizations        []OrganizationInfo `json:"organizations,omitempty"`
	MFAChallengeToken     string             `json:"mfa_challenge_token,omitempty"`
	MFAEnabled            bool               `json:"mfa_enabled"`
	MFAChallengeExpiresAt int64              `json:"mfa_challenge_expires_at,omitempty"`
	MFAEnrollmentRequired bool               `json:"mfa_enrollment_required,omitempty"`
	NeedsOrganization    bool               `json:"needs_organization"`
}

// LoginWithTokensResponse represents a login response with API tokens.
type LoginWithTokensResponse struct {
	SelectedOrganization *OrganizationInfo  `json:"selected_organization,omitempty"`
	RefreshToken         string             `json:"refresh_token"`
	Email                string             `json:"email"`
	Name                 string             `json:"name"`
	LastOrganizationID   string             `json:"last_organization_id,omitempty"`
	AccessToken          string             `json:"access_token"`
	UserID               string             `json:"user_id"`
	SessionID            string             `json:"session_id"`
	SigningKey           string             `json:"signing_key"`
	MFAPolicyBlockedOrg  string             `json:"mfa_policy_blocked_org,omitempty"`
	Organizations        []OrganizationInfo `json:"organizations,omitempty"`
	ExpiresAt            int64              `json:"expires_at"`
	MFAChallengeToken     string             `json:"mfa_challenge_token,omitempty"`
	MFAEnabled            bool               `json:"mfa_enabled"`
	MFAChallengeExpiresAt int64              `json:"mfa_challenge_expires_at,omitempty"`
	MFAEnrollmentRequired bool               `json:"mfa_enrollment_required,omitempty"`
	NeedsOrganization    bool               `json:"needs_organization"`
}

// RegisterRequest represents a registration request.
type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Role     string `json:"role,omitempty"`
}

// RegisterResponse represents a registration response.
type RegisterResponse struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
}

// ForgotPasswordRequest represents a forgot password request.
type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

// ResetPasswordRequest represents a password reset request.
type ResetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// ChangePasswordRequest represents a password change request.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// RefreshTokenRequest represents a token refresh request.
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// RefreshTokenResponse represents a token refresh response.
type RefreshTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	SessionID    string `json:"session_id"`
	ExpiresAt    int64  `json:"expires_at"`
}

// LogoutRequest represents a logout request.
type LogoutRequest struct {
	AllDevices bool `json:"all_devices"`
}

// UserResponse represents a user in responses.
type UserResponse struct {
	Thresholds           *Thresholds        `json:"thresholds,omitempty"`
	Client               *ClientSettings    `json:"client,omitempty"`
	SelectedOrganization *OrganizationInfo  `json:"selected_organization,omitempty"`
	ID                   string             `json:"id"`
	Email                string             `json:"email"`
	Name                 string             `json:"name"`
	LastOrganizationID   string             `json:"last_organization_id,omitempty"`
	CreatedAt            string             `json:"created_at"`
	Organizations        []OrganizationInfo `json:"organizations,omitempty"`
	NeedsOrganization    bool               `json:"needs_organization"`
	MFAEnabled           bool               `json:"mfa_enabled"`
	EmailVerified        bool               `json:"email_verified"`
}

// GoogleOAuthCallbackRequest represents a Google OAuth callback request.
type GoogleOAuthCallbackRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

// UpdateUserRequest represents a user update request.
type UpdateUserRequest struct {
	Name string `json:"name"`
}

// MFAStatusResponse represents MFA status.
type MFAStatusResponse struct {
	BackupCodes []string `json:"backup_codes,omitempty"`
	Enabled     bool     `json:"enabled"`
}

// MFAEnrollRequest represents MFA enrollment request.
type MFAEnrollRequest struct {
	Code string `json:"code"`
}

// MFAVerifyRequest represents MFA verification request.
type MFAVerifyRequest struct {
	Code string `json:"code"`
}

// OAuthCallbackRequest represents OAuth callback.
type OAuthCallbackRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

// OrgUserResponse is one member of the current organisation: the account's
// profile facts plus the membership facts (role, status, joined). There is no
// deployment-wide equivalent — a caller acting in an org sees that org only.
type OrgUserResponse struct {
	LastSeenAt    *int64 `json:"last_seen_at,omitempty"`
	ID            string `json:"id"`
	MemberID      string `json:"member_id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	AvatarURL     string `json:"avatar_url,omitempty"`
	Role          string `json:"role"`
	Status        string `json:"status"`
	JoinedAt      int64  `json:"joined_at"`
	CreatedAt     int64  `json:"created_at"`
	MFAEnabled    bool   `json:"mfa_enabled"`
	EmailVerified bool   `json:"email_verified"`
	Disabled      bool   `json:"disabled"`
}

// RoleOperator is the role for regular users.
const RoleOperator = "operator"

// UserRegisterRequest represents a registration request (alias for RegisterRequest).
type UserRegisterRequest = RegisterRequest

// AuthResponse represents an authentication response.
type AuthResponse struct {
	Token string       `json:"token"`
	User  UserResponse `json:"user"`
}

// ErrorResponse represents an error response.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

// UpdateNameRequest represents a name update request.
type UpdateNameRequest struct {
	Name string `json:"name"`
}

// Thresholds represents threshold settings (alias to domain).
type Thresholds = user.Thresholds

// ClientSettings represents client settings (alias to domain).
type ClientSettings = user.ClientSettings

// UpdateSettingsRequest represents a settings update request.
type UpdateSettingsRequest struct {
	Thresholds *Thresholds     `json:"thresholds,omitempty"`
	Client     *ClientSettings `json:"client,omitempty"`
	Name       string          `json:"name,omitempty"`
	Reset      bool            `json:"reset,omitempty"`
}

// SelectOrganizationRequest represents a request to select an organization.
type SelectOrganizationRequest struct {
	OrganizationID string `json:"organization_id"`
}

// SelectOrganizationResponse represents the response after selecting an organization.
type SelectOrganizationResponse struct {
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
	Role             string `json:"role"`
}
