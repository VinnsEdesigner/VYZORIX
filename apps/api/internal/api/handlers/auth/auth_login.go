package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	emailService "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/email"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/metrics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/redaction"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.LoginRequest
	_ openapi.LoginResult
	_ openapi.LoginWithTokensResult
	_ openapi.ErrorResponse
)

// defaultLockoutThreshold is how many consecutive failed logins lock an account
// when the organisation has set no policy of its own.
const defaultLockoutThreshold = 5

// LockoutPolicySource supplies the organisation policy the login lockout
// honours: how many failures to allow, and the organisation whose membership is
// suspended when the limit is reached.
type LockoutPolicySource interface {
	// LockoutThreshold returns the organisation's failed-login threshold, or 0 when
	// it has set none.
	LockoutThreshold(ctx context.Context, orgID string) (int, error)
}

// LoginHandler handles POST /v1/auth/login.
type LoginHandler struct {
	authService  *auth.AuthService
	presenter    *response.Presenter
	emailService *emailService.Service
	lockout      *LoginLockout
	// lockoutPolicy is optional. When set, an organisation chooses its own
	// failed-login threshold, and that threshold locks access to that organisation
	// for the lockout window rather than locking the whole account.
	lockoutPolicy LockoutPolicySource
}

// SetLockoutPolicySource wires the organisation lockout policy reader.
func (h *LoginHandler) SetLockoutPolicySource(source LockoutPolicySource) {
	h.lockoutPolicy = source
}

// WithLockoutPolicy is the fluent form used by the handler set, so the wiring
// reads as one expression rather than a statement before the literal.
func (h *LoginHandler) WithLockoutPolicy(source LockoutPolicySource) *LoginHandler {
	h.lockoutPolicy = source

	return h
}

// lockoutScopeFor resolves the organisation this attempt is counted against and
// the failure threshold that applies to it.
//
// The organisation is looked up before authentication, so an attacker cannot pick
// the threshold by choosing a different organisation. When the address does not
// exist, or belongs to zero or several organisations, there is no single org to
// scope to: the attempt is tracked against the account and the deployment default
// applies. A stricter per-org policy must not become a way to tell one account from
// another.
func (h *LoginHandler) lockoutScopeFor(ctx context.Context, email string) (string, int) {
	if h.lockoutPolicy == nil {
		return "", defaultLockoutThreshold
	}

	orgID := h.authService.SoleOrganizationIDByEmail(ctx, email)
	if orgID == "" {
		return "", defaultLockoutThreshold
	}

	threshold, err := h.lockoutPolicy.LockoutThreshold(ctx, orgID)
	if err != nil || threshold <= 0 {
		return orgID, defaultLockoutThreshold
	}

	return orgID, threshold
}

// LoginLockout provides login attempt tracking with device fingerprinting.
type LoginLockout struct {
	attempts    map[string]*LoginAttemptInfo
	lastCleanup time.Time
	mu          sync.RWMutex
}

// maxLockoutEntries caps the tracked-emails map. The key is the email supplied by
// an unauthenticated caller, so the map must be bounded.
const maxLockoutEntries = 10000

// lockoutEvictBatch is how many entries are dropped when the map is at capacity.
// Evicting a batch (rather than one) keeps the eviction cost amortized O(1) per
// call instead of scanning the map on every request.
const lockoutEvictBatch = 100

// lockoutSweepInterval is the minimum spacing between full expiry sweeps.
const lockoutSweepInterval = 10 * time.Minute

// lockoutEntryTTL is how long an entry with no active lock is remembered before
// it can be swept.
const lockoutEntryTTL = 1 * time.Hour

// LoginAttemptInfo tracks login attempts with device fingerprint.
// loginAttemptKey scopes a failed-attempt record. When the caller has a single
// organisation we track the attempt per organisation, so reaching that
// organisation's threshold locks access to *it* for a period rather than locking
// the account out of every organisation it belongs to. Without an organisation
// there is nothing to scope to, so the key is the address alone.
func loginAttemptKey(email, orgID string) string {
	if orgID == "" {
		return email
	}

	return email + "|" + orgID
}

type LoginAttemptInfo struct {
	FirstAt     time.Time
	LockedUntil *time.Time
	LastIP      string
	UserAgent   string
	Count       int
}

// NewLoginLockout creates a new login lockout tracker.
func NewLoginLockout() *LoginLockout {
	return &LoginLockout{
		attempts:    make(map[string]*LoginAttemptInfo),
		lastCleanup: time.Now(),
	}
}

// evictStaleLocked bounds the tracked-emails map. Caller holds l.mu.
//
// Two independent mechanisms, both kept off the hot path:
//   - a time-based sweep of expired, unlocked entries, at most once per
//     sweepInterval, and
//   - a size cap that evicts a small batch when the map is full.
//
// The full scan is NOT run on every call once the map is at capacity: doing so
// would make each request O(n) precisely while an attacker is spraying emails,
// turning the defence into the amplifier.
func (l *LoginLockout) evictStaleLocked() {
	now := time.Now()

	if len(l.attempts) >= maxLockoutEntries {
		// At capacity: drop a bounded batch without scanning the whole map.
		evicted := 0
		for email := range l.attempts {
			delete(l.attempts, email)
			evicted++
			if evicted >= lockoutEvictBatch {
				break
			}
		}
		l.lastCleanup = now

		return
	}

	if now.Sub(l.lastCleanup) < lockoutSweepInterval {
		return
	}

	for email, info := range l.attempts {
		locked := info.LockedUntil != nil && now.Before(*info.LockedUntil)
		if !locked && now.Sub(info.FirstAt) > lockoutEntryTTL {
			delete(l.attempts, email)
		}
	}
	l.lastCleanup = now
}

// RecordFailed records a failed login attempt. threshold is how many consecutive
// failures lock the account: the organisation's policy when it set one, otherwise
// the deployment default of 5.
func (l *LoginLockout) RecordFailed(email, orgID, ip, userAgent string, threshold int) bool {
	if threshold <= 0 {
		threshold = defaultLockoutThreshold
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	// Bound the map: entries are keyed by the (attacker-supplied) email, so an
	// unauthenticated spray of unique emails would otherwise grow it without limit.
	l.evictStaleLocked()

	key := loginAttemptKey(email, orgID)

	info, exists := l.attempts[key]
	now := time.Now()

	if !exists {
		l.attempts[key] = &LoginAttemptInfo{
			Count:     1,
			FirstAt:   now,
			LastIP:    ip,
			UserAgent: userAgent,
		}
		return true
	}

	// Reset if lockout expired.
	if info.LockedUntil != nil && now.After(*info.LockedUntil) {
		info.Count = 1
		info.FirstAt = now
		info.LockedUntil = nil
		info.LastIP = ip
		info.UserAgent = userAgent
		return true
	}

	info.Count++
	info.LastIP = ip
	info.UserAgent = userAgent

	// Lock at the threshold the caller supplied: the organisation's policy, or the
	// deployment default when it set none. The lock is time-boxed, not a suspension:
	// it denies access for the lockout window, then lifts on its own.
	if info.Count >= threshold {
		lockedUntil := now.Add(lockoutEntryTTL)
		info.LockedUntil = &lockedUntil
		return false // Now locked.
	}

	return true
}

// IsLocked checks if an account is locked.
func (l *LoginLockout) IsLocked(email, orgID string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()

	info, exists := l.attempts[loginAttemptKey(email, orgID)]
	if !exists || info.LockedUntil == nil {
		return false
	}
	return time.Now().Before(*info.LockedUntil)
}

// Clear clears failed attempts for successful login.
func (l *LoginLockout) Clear(email, orgID string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.attempts, email)
}

// GetAttemptsRemaining reports how many more failures are allowed before the lock.
// threshold is the organisation's value, so the count reflects the policy actually
// in force rather than the deployment default.
func (l *LoginLockout) GetAttemptsRemaining(email, orgID string, threshold int) int {
	if threshold <= 0 {
		threshold = defaultLockoutThreshold
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	info, exists := l.attempts[loginAttemptKey(email, orgID)]
	if !exists {
		return threshold
	}

	remaining := threshold - info.Count
	if remaining < 0 {
		return 0
	}

	return remaining
}

// RetryAfter returns time until lockout expires.
func (l *LoginLockout) RetryAfter(email, orgID string) time.Duration {
	l.mu.RLock()
	defer l.mu.RUnlock()

	info, exists := l.attempts[loginAttemptKey(email, orgID)]
	if !exists || info.LockedUntil == nil {
		return 0
	}
	return time.Until(*info.LockedUntil)
}

// NewLoginHandler creates a new LoginHandler.
func NewLoginHandler(authService *auth.AuthService, presenter *response.Presenter, emailService *emailService.Service) *LoginHandler {
	return &LoginHandler{
		authService:  authService,
		presenter:    presenter,
		emailService: emailService,
		lockout:      NewLoginLockout(),
	}
}

// Handle handles POST /v1/auth/login.
// @Summary      User login
// @Description  Authenticates a user with email/password and starts a session
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.LoginRequest  true  "login credentials"
// @Success      200  {object}  openapi.LoginResult  "login result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "invalid credentials"
// @Failure      423  {object}  openapi.ErrorResponse  "account locked"
// @Router       /auth/login [post]
func (h *LoginHandler) Handle(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "Invalid request")
		return
	}

	// Normalize email (trim whitespace and lowercase).
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	if req.Email == "" || req.Password == "" {
		h.presenter.BadRequest(c, "email and password required")
		return
	}

	// Get device fingerprint.
	ipAddress := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")
	deviceFingerprint := h.generateDeviceFingerprint(c, req.Email)

	// The organisation this attempt counts against, and its threshold. Resolved
	// before the check so one organisation's failures lock that organisation, not
	// the whole account.
	lockOrg, lockThreshold := h.lockoutScopeFor(c.Request.Context(), req.Email)

	// Check lockout BEFORE any expensive operations.
	if h.lockout.IsLocked(req.Email, lockOrg) {
		retryAfter := h.lockout.RetryAfter(req.Email, lockOrg)
		h.presenter.OK(c, openapi.LoginResult{Error: "account_locked", Message: "Too many failed attempts. Access is temporarily locked.", RetryAfter: int64Ptr(int64(retryAfter.Seconds())), LockedUntil: int64Ptr(time.Now().Add(retryAfter).UnixMilli())})
		return
	}

	// Validate email format using enterprise-grade validator.
	if _, err := infraauth.ValidateEmail(req.Email); err != nil {
		h.presenter.Unauthorized(c, "invalid email or password")
		return
	}

	// Add request timeout.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	// Attempt login with device fingerprint for hardened verification.
	result, session, err := h.authService.LoginWithDevice(ctx, &req, &auth.DeviceInfo{
		IPAddress:         ipAddress,
		UserAgent:         userAgent,
		DeviceFingerprint: deviceFingerprint,
	}, auth.SessionMeta{IPAddress: ipAddress, UserAgent: userAgent})

	success := err == nil
	metrics.Get().RecordLogin(success)

	if err != nil {
		// Record failed attempt.
		h.lockout.RecordFailed(req.Email, lockOrg, ipAddress, userAgent, lockThreshold)

		switch {
		case errors.Is(err, application.ErrInvalidCredentials):
			h.presenter.Unauthorized(c, "invalid email or password")
		case errors.Is(err, application.ErrEmailNotVerified):
			h.presenter.Unauthorized(c, "please verify your email address before logging in")
		case errors.Is(err, application.ErrMFARequired):
			// Clear lockout on successful credential verification.
			h.lockout.Clear(req.Email, lockOrg)
			h.presenter.OK(c, openapi.LoginResult{
				RequiresMFA:           true,
				UserID:                result.UserID,
				MFAChallengeToken:     result.MFAChallengeToken,
				MFAChallengeExpiresAt: int64Ptr(result.MFAChallengeExpiresAt),
				MFAEnrollmentRequired: result.MFAEnrollmentRequired,
			})
		case errors.Is(err, application.ErrAccountLocked):
			h.presenter.OK(c, openapi.ErrorResponse{
				Error:   "account_locked",
				Message: "Account temporarily locked due to suspicious activity",
			})
		case errors.Is(err, application.ErrUserDisabled):
			h.presenter.Forbidden(c, "this account has been disabled")
		default:
			slog.Info("login error",
				"trace_id", middleware.GetTraceID(c),
				"error", redaction.DefaultRedactor.Redact(err.Error()))
			h.presenter.InternalError(c, "an error occurred")
		}

		return
	}

	// Clear failed attempts on successful login.
	h.lockout.Clear(req.Email, lockOrg)

	// Send login notification for NEW device/IP (not for remembered devices).
	if h.authService.ShouldNotifyLogin(ctx, result.UserID, ipAddress, userAgent, deviceFingerprint) {
		go func() {
			if h.emailService != nil && result != nil {
				loginData := emailService.LoginNotificationData{
					UserName:  result.Name,
					IPAddress: ipAddress,
					UserAgent: userAgent,
					Location:  "Unknown",
					Device:    userAgent,
					Timestamp: time.Now().Format(time.RFC1123),
				}

				if err := h.emailService.SendNewLoginNotificationEmail(context.Background(), result.Email, loginData); err != nil {
					slog.Warn("failed to send login notification email",
						"userId", result.UserID,
						"email", redaction.DefaultRedactor.Redact(result.Email),
						"error", err)
				}
			}
		}()
	}

	// Create session cookie with session ID (not user ID).
	if session != nil && h.authService.GetSessionManager() != nil {
		cookie, err := h.authService.GetSessionManager().CreateCookie(session.ID)
		if err != nil {
			h.presenter.InternalError(c, "Failed to create session")
			return
		}
		h.presenter.SetSessionCookie(c, cookie)
	}

	// Audit successful login (recorded to audit_logs with trace_id correlation).
	h.presenter.LoginSuccess(c, result.UserID, result.Email)

	h.presenter.OK(c, result)
}

// This endpoint is for non-browser clients that need JWT access tokens and refresh tokens.
// It does NOT set session cookies - only returns tokens in the response body.
// HandleWithTokens handles POST /v1/auth/login/tokens.
// @Summary      User login (token response)
// @Description  Authenticates a user and returns access/refresh tokens instead of a cookie
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.LoginRequest  true  "login credentials"
// @Success      200  {object}  openapi.LoginWithTokensResult  "login result with tokens"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "invalid credentials"
// @Router       /auth/login/tokens [post]
func (h *LoginHandler) HandleWithTokens(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "Invalid request")
		return
	}

	// Normalize email.
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	if req.Email == "" || req.Password == "" {
		h.presenter.BadRequest(c, "email and password required")
		return
	}

	// Capture the client address and user agent so the session row records them,
	// matching the cookie login path (the profile page reads them).
	ipAddress := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")

	// Same org-scoped threshold as the cookie path, so the two logins agree about
	// who is locked out of what.
	lockOrg, lockThreshold := h.lockoutScopeFor(c.Request.Context(), req.Email)

	// Check lockout BEFORE any expensive operations.
	if h.lockout.IsLocked(req.Email, lockOrg) {
		retryAfter := h.lockout.RetryAfter(req.Email, lockOrg)
		h.presenter.OK(c, openapi.LoginWithTokensResult{Error: "account_locked", Message: "Too many failed attempts. Access is temporarily locked.", RetryAfter: int64Ptr(int64(retryAfter.Seconds())), LockedUntil: int64Ptr(time.Now().Add(retryAfter).UnixMilli())})
		return
	}

	// Validate email format.
	if _, err := infraauth.ValidateEmail(req.Email); err != nil {
		h.presenter.BadRequest(c, "Invalid email format")
		return
	}

	// Add timeout.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	// Login with tokens.
	result, err := h.authService.LoginWithTokens(ctx, &req, auth.SessionMeta{IPAddress: ipAddress, UserAgent: userAgent})
	if err != nil {
		switch {
		case errors.Is(err, application.ErrMFARequired):
			// MFA is required - return partial response with mfa_required flag.
			// MFA is about user's own account security, not organization role.
			h.presenter.OK(c, openapi.LoginWithTokensResult{
				RequiresMFA:           true,
				UserID:                result.UserID,
				Email:                 result.Email,
				Name:                  result.Name,
				MFAEnabled:            true,
				MFAChallengeToken:     result.MFAChallengeToken,
				MFAChallengeExpiresAt: int64Ptr(result.MFAChallengeExpiresAt),
				MFAEnrollmentRequired: result.MFAEnrollmentRequired,
			})
		case errors.Is(err, application.ErrInvalidCredentials):
			h.lockout.RecordFailed(req.Email, lockOrg, c.ClientIP(), c.GetHeader("User-Agent"), lockThreshold)
			h.presenter.Unauthorized(c, "Invalid email or password")
		case errors.Is(err, application.ErrUserDisabled):
			h.presenter.Forbidden(c, "this account has been disabled")
		default:
			h.presenter.InternalError(c, "Login failed")
		}
		return
	}

	// Clear lockout on successful login.
	h.lockout.Clear(req.Email, lockOrg)

	// Return tokens (no cookie set - this is for API clients).
	h.presenter.OK(c, result)
}

// generateDeviceFingerprint creates a fingerprint from request headers.
func (h *LoginHandler) generateDeviceFingerprint(c *gin.Context, email string) string {
	// Combine available signals for device fingerprint.
	ua := c.GetHeader("User-Agent")
	acceptLang := c.GetHeader("Accept-Language")
	acceptEnc := c.GetHeader("Accept-Encoding")
	ip := c.ClientIP()

	// Use crypto/sha256 for consistent fingerprint.
	combined := ip + "|" + email + "|" + ua + "|" + acceptLang + "|" + acceptEnc
	fingerprint := auth.HashFingerprint(combined)
	return fingerprint
}
