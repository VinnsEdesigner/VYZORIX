package auth

import (
	"errors"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.MFAStatusResult
	_ openapi.MFAEnrollResult
	_ openapi.MFAVerifySetupRequest
	_ openapi.MFAVerifySetupResult
	_ openapi.MFADisableRequest
	_ openapi.MFABackupCodeRequest
	_ openapi.MFABackupCodeResult
	_ openapi.MFARegenerateRequest
	_ openapi.MFARegenerateResult
	_ openapi.MFAVerifyRequest
	_ openapi.MFAVerifyResult
	_ openapi.SuccessResult
	_ openapi.ErrorResponse
)

// MFAHandler handles MFA endpoints.
type MFAHandler struct {
	authService *appauth.AuthService
	userRepo    user.Repository
	presenter   *response.Presenter
	auditLogger *audit.Logger
}

// NewMFAHandler creates a new MFAHandler.
func NewMFAHandler(authService *appauth.AuthService, userRepo user.Repository, presenter *response.Presenter) *MFAHandler {
	return &MFAHandler{authService: authService, userRepo: userRepo, presenter: presenter}
}

// SetAuditLogger sets the audit logger for MFA operations.
func (h *MFAHandler) SetAuditLogger(logger *audit.Logger) {
	h.auditLogger = logger
}

// getUserFromSession extracts user ID from the authenticated session.
func (h *MFAHandler) getUserFromSession(c *gin.Context) (string, error) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		return "", application.ErrUnauthorized
	}
	return user.ID, nil
}

// mfaStatusOrgID resolves the organisation whose MFA policy applies.
func mfaStatusOrgID(c *gin.Context) string {
	if sess := middleware.GetSession(c); sess != nil && sess.SelectedOrganizationID != "" {
		return sess.SelectedOrganizationID
	}
	if user := middleware.GetUserFromContext(c); user != nil {
		return user.LastOrganizationID
	}
	return ""
}

func (h *MFAHandler) writeMFAError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrInvalidInput):
		h.presenter.BadRequest(c, "invalid MFA request")
	case errors.Is(err, application.ErrForbidden):
		h.presenter.Forbidden(c, "MFA operation not allowed")
	case errors.Is(err, application.ErrInvalidCredentials):
		h.presenter.Unauthorized(c, "invalid MFA code")
	default:
		h.presenter.InternalError(c, "MFA operation failed")
	}
}

// GetMFAStatus handles GET /v1/auth/mfa/status.
// @Summary      Get MFA status
// @Description  Returns detailed MFA enrollment status for the current user
// @Tags         mfa
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.MFAStatusResult  "MFA status"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/mfa/status [get]
func (h *MFAHandler) GetMFAStatus(c *gin.Context) {
	opID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	status, err := h.authService.GetMFAStatus(c.Request.Context(), opID, mfaStatusOrgID(c))
	if err != nil {
		h.presenter.InternalError(c, "")
		return
	}

	result := openapi.MFAStatusResult{
		MFAEnabled:               status.Enabled,
		RequiredByOrg:            status.RequiredByOrg,
		RequiredForInstanceAdmin: status.RequiredForInstanceAdmin,
		BackupCodesRemaining:     status.BackupCodesRemaining,
		Method:                   status.Method,
	}
	if status.EnrolledAt != nil {
		result.EnrolledAt = int64Ptr(status.EnrolledAt.UnixMilli())
	}
	if status.LastVerifiedAt != nil {
		result.LastVerifiedAt = int64Ptr(status.LastVerifiedAt.UnixMilli())
	}
	h.presenter.OK(c, result)
}

// EnrollMFA handles POST /v1/auth/mfa/enroll.
// @Summary      Start MFA enrollment
// @Description  Creates a pending TOTP enrollment and returns the secret and otpauth URI
// @Tags         mfa
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.MFAEnrollResult  "pending enrollment"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/mfa/enroll [post]
func (h *MFAHandler) EnrollMFA(c *gin.Context) {
	opID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	op, err := h.userRepo.FindByID(c.Request.Context(), opID)
	if err != nil {
		h.presenter.InternalError(c, "")
		return
	}

	result, err := h.authService.StartMFAEnrollment(c.Request.Context(), opID, op.Email)
	if err != nil {
		h.writeMFAError(c, err)
		return
	}

	h.presenter.OK(c, openapi.MFAEnrollResult{
		EnrollmentID: result.EnrollmentID,
		Secret:       result.Secret,
		URI:          result.URI,
		ExpiresAt:    result.ExpiresAt.UnixMilli(),
	})
}

// VerifySetupMFA handles POST /v1/auth/mfa/verify-setup.
// @Summary      Complete MFA enrollment
// @Description  Verifies the pending TOTP secret, enables MFA, and returns one-time backup codes
// @Tags         mfa
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.MFAVerifySetupRequest  true  "enrollment id and TOTP code"
// @Success      200  {object}  openapi.MFAVerifySetupResult  "MFA enabled with backup codes"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated / invalid code"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/mfa/verify-setup [post]
func (h *MFAHandler) VerifySetupMFA(c *gin.Context) {
	var req openapi.MFAVerifySetupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "enrollment_id and code are required")
		return
	}

	opID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	result, err := h.authService.VerifyMFASetup(c.Request.Context(), opID, req.EnrollmentID, req.Code, middleware.GetCurrentSessionID(c))
	if err != nil {
		h.writeMFAError(c, err)
		return
	}

	h.presenter.OK(c, openapi.MFAVerifySetupResult{
		Enabled:     true,
		BackupCodes: result.BackupCodes,
		EnrolledAt:  result.EnrolledAt.UnixMilli(),
	})
}

// DisableMFA handles POST /v1/auth/mfa/disable.
// @Summary      Disable MFA
// @Description  Disables MFA after verifying a TOTP or backup code
// @Tags         mfa
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.MFADisableRequest  true  "TOTP code or backup code"
// @Success      200  {object}  openapi.SuccessResult  "disabled"
// @Failure      400  {object}  openapi.ErrorResponse  "code required"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated / invalid code"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/mfa/disable [post]
func (h *MFAHandler) DisableMFA(c *gin.Context) {
	var req openapi.MFADisableRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "code or backup_code is required")
		return
	}
	if req.Code == "" && req.BackupCode == "" {
		h.presenter.BadRequest(c, "code or backup_code is required")
		return
	}

	opID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	if req.Code != "" {
		if _, err := h.authService.VerifyTOTPForUser(c.Request.Context(), opID, req.Code); err != nil {
			h.presenter.Unauthorized(c, "Invalid MFA code")
			return
		}
	} else {
		valid, err := h.authService.VerifyBackupCode(c.Request.Context(), opID, req.BackupCode)
		if err != nil || !valid {
			h.presenter.Unauthorized(c, "Invalid backup code")
			return
		}
	}

	if err := h.authService.DisableMFA(c.Request.Context(), opID); err != nil {
		h.presenter.InternalError(c, "")
		return
	}

	h.presenter.OK(c, openapi.SuccessResult{Success: true})
}

// VerifyBackupCode handles POST /v1/auth/mfa/verify-backup.
// @Summary      Verify MFA backup code
// @Description  Verifies and consumes a backup code for a user with MFA enabled
// @Tags         mfa
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.MFABackupCodeRequest  true  "backup code"
// @Success      200  {object}  openapi.MFABackupCodeResult  "valid"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated / invalid code"
// @Failure      403  {object}  openapi.ErrorResponse  "MFA not enabled"
// @Router       /auth/mfa/verify-backup [post]
func (h *MFAHandler) VerifyBackupCode(c *gin.Context) {
	var req openapi.MFABackupCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "")
		return
	}

	opID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	op, err := h.userRepo.FindByID(c.Request.Context(), opID)
	if err != nil || !op.HasMFA() {
		h.presenter.Forbidden(c, "")
		return
	}

	valid, err := h.authService.VerifyBackupCode(c.Request.Context(), opID, req.Code)
	if err != nil || !valid {
		h.presenter.Unauthorized(c, "")
		return
	}

	h.presenter.OK(c, openapi.MFABackupCodeResult{Valid: true})
}

// RegenerateBackupCodes handles POST /v1/auth/mfa/regenerate-backup-codes.
// @Summary      Regenerate MFA backup codes
// @Description  Replaces the backup codes after verifying a TOTP code
// @Tags         mfa
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.MFARegenerateRequest  true  "TOTP code"
// @Success      200  {object}  openapi.MFARegenerateResult  "new backup codes"
// @Failure      400  {object}  openapi.ErrorResponse  "code required"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated / invalid code"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/mfa/regenerate-backup-codes [post]
func (h *MFAHandler) RegenerateBackupCodes(c *gin.Context) {
	var req openapi.MFARegenerateRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Code == "" {
		h.presenter.BadRequest(c, "code is required")
		return
	}

	opID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	if _, err := h.authService.VerifyTOTPForUser(c.Request.Context(), opID, req.Code); err != nil {
		h.presenter.Unauthorized(c, "Invalid MFA code")
		return
	}

	codes, err := h.authService.RegenerateBackupCodes(c.Request.Context(), opID)
	if err != nil {
		h.presenter.InternalError(c, "")
		return
	}

	h.presenter.OK(c, openapi.MFARegenerateResult{BackupCodes: codes})
}

// VerifyMFA handles POST /v1/auth/mfa/verify.
// @Summary      Verify MFA (login)
// @Description  Completes login by consuming a challenge token and an MFA code
// @Tags         mfa
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.MFAVerifyRequest  true  "challenge token and MFA code"
// @Success      200  {object}  openapi.MFAVerifyResult  "session with tokens"
// @Failure      400  {object}  openapi.ErrorResponse  "challenge_token and code required"
// @Failure      401  {object}  openapi.ErrorResponse  "invalid MFA code or challenge"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/mfa/verify [post]
func (h *MFAHandler) VerifyMFA(c *gin.Context) {
	var req openapi.MFAVerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChallengeToken == "" || req.Code == "" {
		h.presenter.BadRequest(c, "challenge_token and code are required")
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.MFAVerifyAttempt(c.Request.Context(), "", c.ClientIP(), c.GetHeader("User-Agent"))
	}

	session, op, err := h.authService.VerifyMFAChallenge(c.Request.Context(), req.ChallengeToken, req.Code, appauth.SessionMeta{IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent")})
	if err != nil {
		if h.auditLogger != nil {
			h.auditLogger.MFAVerifyFailed(c.Request.Context(), "", c.ClientIP())
		}
		h.presenter.Unauthorized(c, "Invalid MFA code")
		return
	}
	if !op.IsValid() {
		h.presenter.Unauthorized(c, "Operator is invalid")
		return
	}

	if h.authService.GetSessionManager() != nil {
		cookie, cookieErr := h.authService.GetSessionManager().CreateCookie(session.ID)
		if cookieErr != nil {
			h.presenter.InternalError(c, "Failed to create session")
			return
		}
		h.presenter.SetSessionCookie(c, cookie)
	}

	role := ""
	if m := op.GetMembership(op.LastOrganizationID); m != nil {
		role = string(m.Role)
	}

	refreshToken, err := h.authService.IssueRefreshToken(c.Request.Context(), op.ID, session.ID)
	if err != nil {
		h.presenter.InternalError(c, "Failed to issue refresh token")
		return
	}
	tokenResult, err := h.authService.GenerateAccessToken(c.Request.Context(), op.ID, op.Email, op.Name, role)
	if err != nil {
		h.presenter.InternalError(c, "Failed to generate access token")
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.MFAVerifySuccess(c.Request.Context(), op.ID, session.ID, c.ClientIP())
	}

	h.presenter.OK(c, openapi.MFAVerifyResult{
		Success:      true,
		SessionID:    session.ID,
		AccessToken:  tokenResult.AccessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    tokenResult.ExpiresAt,
		SigningKey:   session.SigningKey,
		User: openapi.MFAUser{
			ID:         op.ID,
			Email:      op.Email,
			Name:       op.Name,
			Role:       role,
			MFAEnabled: op.HasMFA(),
		},
	})
}
