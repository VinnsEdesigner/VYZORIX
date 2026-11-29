package application

import "errors"

var (
	// Auth errors.
	ErrInvalidCredentials     = errors.New("invalid credentials")
	ErrAccountLocked          = errors.New("account locked")
	ErrMFARequired            = errors.New("mfa required")
	ErrInvalidMFACode         = errors.New("invalid mfa code")
	ErrTokenExpired           = errors.New("token expired")
	ErrTokenUsed              = errors.New("token already used")
	ErrEmailNotVerified       = errors.New("email not verified")
	ErrEmailAlreadyVerified   = errors.New("email already verified")
	ErrEmailExists            = errors.New("email already exists")
	ErrUserExists             = errors.New("user already exists")
	ErrPasswordBreached       = errors.New("password found in data breach, please choose another")
	ErrPasswordPolicy         = errors.New("password policy violation")
	ErrBreachCheckUnavailable = errors.New("password verification temporarily unavailable, please try again")
	ErrOAuthFailed            = errors.New("oauth authentication failed")
	ErrUserNotFound           = errors.New("not_found")
	ErrUserDisabled           = errors.New("user account is disabled")

	// Organization errors (multi-tenant).
	ErrNoOrganization             = errors.New("no organization found, please create or join one")
	ErrOrgSelectionRequired       = errors.New("organization selection required")
	ErrInvalidOrganization        = errors.New("invalid organization")
	ErrOrganizationInactive       = errors.New("organization is inactive")
	ErrMembershipInactive         = errors.New("membership is not active")
	ErrNotOrgMember               = errors.New("not a member of this organization")
	ErrCannotDeleteLastSuperAdmin = errors.New("cannot delete the last super_admin of an organization")
	// ErrCannotRemoveLastInstanceAdmin is returned when a change would leave the deployment
	// with no instance administrator — a state with no in-app way back.
	ErrCannotRemoveLastInstanceAdmin = errors.New("cannot remove the last instance admin of the deployment")
	// ErrInvalidInstanceRole is returned when a caller names a role that does not exist.
	ErrInvalidInstanceRole = errors.New("invalid instance role")
	// ErrCannotChangeOwnInstanceRole is returned when a caller tries to change their own
	// instance role. Self-promotion is the obvious attack; self-demotion is the accident that
	// locks an admin out of their own deployment. Neither is allowed.
	ErrCannotChangeOwnInstanceRole = errors.New("cannot change your own instance role")
	// ErrInvalidTTL is returned when a just-in-time elevation asks for a lifetime outside the
	// allowed range. A bounded window is the point of JIT: an unbounded one is a permanent
	// grant wearing a different name.
	ErrInvalidTTL = errors.New("invalid elevation lifetime")

	// Device errors.
	ErrDeviceNotFound  = errors.New("device not found")
	ErrDeviceHijack    = errors.New("device registration conflict")
	ErrDeviceExists    = errors.New("device already exists")
	ErrCommandNotFound = errors.New("command not found")
	ErrCommandFailed   = errors.New("command failed")
	ErrDeviceOnline    = errors.New("device must be offline to transfer")

	// General errors.
	ErrInvalidInput   = errors.New("invalid input")
	ErrInternal       = errors.New("internal error")
	ErrUnauthorized   = errors.New("unauthorized")
	ErrForbidden      = errors.New("forbidden")
	ErrRateLimited    = errors.New("rate limited")
	ErrForbiddenIP    = errors.New("forbidden IP address")
	ErrClientNotFound = errors.New("client not found")
)
