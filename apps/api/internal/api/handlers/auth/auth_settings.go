package auth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/webhook"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

func int64Ptr(v int64) *int64 { return &v }

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.UserSettingsResult
	_ openapi.SettingsResponseResult
	_ openapi.UserSettingsResultLegacy
	_ openapi.UpdateNameRequest
	_ openapi.UpdateSettingsRequest
	_ openapi.ThresholdsResult
	_ openapi.ThresholdUpdateRequest
	_ openapi.NotificationSettings
	_ openapi.NotificationUpdateRequest
	_ openapi.PreferencesResult
	_ openapi.WebhookTestResult
	_ openapi.WebhookSecretResult
	_ openapi.ErrorResponse
)

// SettingsAuditEvent represents an audit event for settings changes.
type SettingsAuditEvent struct {
	Changes   map[string]interface{} `json:"changes,omitempty"`
	Action    string                 `json:"action"`
	Section   string                 `json:"section"`
	IPAddress string                 `json:"ipAddress"`
	UserAgent string                 `json:"userAgent"`
	Error     string                 `json:"error,omitempty"`
	Success   bool                   `json:"success"`
}

// SettingsHandler handles /me settings endpoints.
type SettingsHandler struct {
	authService     *auth.AuthService
	userRepo        userdomain.Repository
	settingsService *auth.ClientSettingsService
	presenter       *response.Presenter
	rateLimiter     *middleware.SettingsRateLimiterMiddleware
	auditLogger     *audit.Logger
}

func NewSettingsHandler(
	authService *auth.AuthService,
	userRepo userdomain.Repository,
	orgPrefs auth.OrgPreferenceSource,
	presenter *response.Presenter,
	rateLimiter *middleware.SettingsRateLimiterMiddleware,
) *SettingsHandler {
	if rateLimiter == nil {
		rateLimiter = middleware.NewSettingsRateLimiterMiddleware(nil)
	}
	return &SettingsHandler{
		authService:     authService,
		userRepo:        userRepo,
		settingsService: auth.NewClientSettingsService(userRepo, orgPrefs),
		presenter:       presenter,
		rateLimiter:     rateLimiter,
	}
}

// SetAuditLogger sets the audit logger for settings operations.
func (h *SettingsHandler) SetAuditLogger(logger *audit.Logger) {
	h.auditLogger = logger
}

// RateLimitMiddleware returns rate limit middleware for settings endpoints.
func (h *SettingsHandler) RateLimitMiddleware() gin.HandlersChain {
	return gin.HandlersChain{
		h.rateLimiter.SettingsGetLimit(),
	}
}

// logSettingsAudit logs an audit event for settings operations.
func (h *SettingsHandler) logSettingsAudit(c *gin.Context, userID string, event *SettingsAuditEvent) {
	if h.auditLogger == nil {
		return
	}

	// Extract client info from gin context.
	ipAddress := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")
	ctx := c.Request.Context()

	// Build metadata from changes.
	metadata := make(map[string]string)
	if event.Changes != nil {
		for k, v := range event.Changes {
			if strVal, ok := v.(string); ok {
				metadata[k] = strVal
			}
		}
	}
	metadata["section"] = event.Section
	metadata["action"] = event.Action

	if event.Action == "webhook_test" {
		if url, ok := event.Changes["url"].(string); ok {
			var responseTime int64
			if rt, ok := event.Changes["responseTime"].(int64); ok {
				responseTime = rt
			}
			h.auditLogger.WebhookTest(ctx, userID, url, ipAddress, userAgent, event.Success, responseTime)
			return
		}
	}

	if event.Action == "webhook_rotate" {
		h.auditLogger.WebhookSecretRotated(ctx, userID, ipAddress, userAgent)
		return
	}

	h.auditLogger.SettingsChanged(ctx, userID, event.Section, event.Action, ipAddress, userAgent, metadata)
}

// getUserFromSession extracts user ID from the authenticated session.
// The cookieAuth middleware already validated the session and decrypted the.
// cookie, populating the user in the gin context. Re-reading the raw.
// (encrypted) vyz_session cookie and passing it to ValidateSession is wrong —.
// ValidateSession expects the decrypted session ID, not the cookie ciphertext.
// We reuse the context value the middleware set instead of re-validating.
func (h *SettingsHandler) getUserFromSession(c *gin.Context) (string, error) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		return "", application.ErrUnauthorized
	}

	return user.ID, nil
}

// GetSettings handles GET /v1/auth/me/settings.
// @Summary      Get user settings
// @Description  Returns the current user's settings
// @Tags         settings
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.UserSettingsResult  "user settings"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to get settings"
// @Router       /me/settings [get]
func (h *SettingsHandler) GetSettings(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	// Get all user settings.
	settings, err := h.userRepo.GetUserSettings(ctx, userID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get settings")
		return
	}

	redactNotificationSecrets(settings.Notifications)
	h.presenter.OK(c, settings)
}

// UpdateName handles PATCH /v1/auth/me.
// @Summary      Update user name
// @Description  Updates the current user's display name
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.UpdateNameRequest  true  "new name"
// @Success      200  {object}  openapi.UserSettingsResultLegacy  "updated user"
// @Failure      400  {object}  openapi.ErrorResponse  "name required / invalid body"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/me [patch]
func (h *SettingsHandler) UpdateName(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		if errors.Is(err, application.ErrUnauthorized) || errors.Is(err, application.ErrTokenExpired) {
			h.presenter.Unauthorized(c, "not authenticated")
			return
		}

		h.presenter.InternalError(c, "an error occurred")

		return
	}

	var req struct {
		Name      *string `json:"name"`
		AvatarURL *string `json:"avatar_url"`
	}

	if err = c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid JSON body")
		return
	}

	if (req.Name == nil || *req.Name == "") && req.AvatarURL == nil {
		h.presenter.BadRequest(c, "name is required")
		return
	}

	var user *userdomain.User

	if req.Name != nil && *req.Name != "" {
		user, err = h.authService.UpdateUserName(c.Request.Context(), userID, *req.Name)
		if err != nil {
			h.presenter.InternalError(c, "update failed")
			return
		}
	}

	if req.AvatarURL != nil {
		user, err = h.authService.UpdateUserAvatar(c.Request.Context(), userID, *req.AvatarURL)
		if err != nil {
			h.presenter.InternalError(c, "update failed")
			return
		}
	}

	h.presenter.OK(c, openapi.UserSettingsResultLegacy{
		ID:            user.ID,
		Email:         user.Email,
		Name:          user.Name,
		AvatarURL:     user.AvatarURL,
		Role:          h.getUserRole(c, user),
		MFAEnabled:    user.MFAEnabled,
		EmailVerified: user.EmailVerified,
		Client:        &openapi.ClientSettings{ServerURL: user.ClientSettings.ServerURL, DeviceID: user.ClientSettings.DeviceID, RequestTimeoutMs: user.ClientSettings.RequestTimeoutMs, LogBufferLimit: user.ClientSettings.LogBufferLimit, SignalHistoryLimit: user.ClientSettings.SignalHistoryLimit, AutoReconnect: user.ClientSettings.AutoReconnect, StrictHmac: user.ClientSettings.StrictHmac, NotificationsEnabled: user.ClientSettings.NotificationsEnabled},
	})
}

// getUserRole returns the user's role in the current organization context.
func (h *SettingsHandler) getUserRole(c *gin.Context, user *userdomain.User) string {
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		return ""
	}
	if m := user.GetMembership(orgID); m != nil {
		return string(m.Role)
	}
	return ""
}

// UpdateSettings handles PATCH /v1/auth/me/settings.
// @Summary      Update user settings
// @Description  Updates the current user's settings
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.UpdateSettingsRequest  true  "settings updates"
// @Success      200  {object}  openapi.SettingsResponseResult  "updated settings"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid body"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/settings [patch]
func (h *SettingsHandler) UpdateSettings(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		if errors.Is(err, application.ErrUnauthorized) || errors.Is(err, application.ErrTokenExpired) {
			h.presenter.Unauthorized(c, "not authenticated")
			return
		}

		h.presenter.InternalError(c, "an error occurred")

		return
	}

	var req auth.UpdateSettingsRequest
	if err = c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid JSON body")
		return
	}

	if req.Reset {
		if _, err = h.authService.ResetSettings(c.Request.Context(), userID); err != nil {
			h.presenter.InternalError(c, "update failed")
			return
		}
	} else {
		if _, err = h.authService.UpdateSettings(c.Request.Context(), userID, &req); err != nil {
			h.presenter.InternalError(c, "update failed")
			return
		}
	}

	// Return the full UserSettings (same shape as GET /me/settings) so the.
	// client receives thresholds + notifications alongside client settings.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	settings, err := h.userRepo.GetUserSettings(ctx, userID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get settings")
		return
	}

	redactNotificationSecrets(settings.Notifications)
	h.presenter.OK(c, settings)
}

// GetThresholds handles GET /v1/auth/me/thresholds.
// @Summary      Get user thresholds
// @Description  Returns the current user's alert thresholds
// @Tags         settings
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.ThresholdsResult  "thresholds"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/thresholds [get]
func (h *SettingsHandler) GetThresholds(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	thresholds, err := h.userRepo.GetThresholds(ctx, userID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get thresholds")
		return
	}

	h.presenter.OK(c, thresholds)
}

// ThresholdUpdateRequest represents thresholds update request.
type ThresholdUpdateRequest struct {
	RiskWarn    *int `json:"riskWarn,omitempty"`
	RiskCrit    *int `json:"riskCrit,omitempty"`
	ThermalWarn *int `json:"thermalWarn,omitempty"`
	ThermalCrit *int `json:"thermalCrit,omitempty"`
	BufferWarn  *int `json:"bufferWarn,omitempty"`
	BufferCrit  *int `json:"bufferCrit,omitempty"`
}

// UpdateThresholds handles PATCH /v1/auth/me/thresholds.
// @Summary      Update user thresholds
// @Description  Updates the current user's alert thresholds
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.ThresholdUpdateRequest  true  "threshold updates"
// @Success      200  {object}  openapi.ThresholdsResult  "updated thresholds"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid body"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/thresholds [patch]
func (h *SettingsHandler) UpdateThresholds(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	var req ThresholdUpdateRequest
	if err = c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid JSON body")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	thresholds, err := h.userRepo.GetThresholds(ctx, userID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get current thresholds")
		return
	}

	if req.RiskWarn != nil {
		thresholds.RiskWarn = *req.RiskWarn
	}
	if req.RiskCrit != nil {
		thresholds.RiskCrit = *req.RiskCrit
	}
	if req.ThermalWarn != nil {
		thresholds.ThermalWarn = *req.ThermalWarn
	}
	if req.ThermalCrit != nil {
		thresholds.ThermalCrit = *req.ThermalCrit
	}
	if req.BufferWarn != nil {
		thresholds.BufferWarn = *req.BufferWarn
	}
	if req.BufferCrit != nil {
		thresholds.BufferCrit = *req.BufferCrit
	}

	if err = h.userRepo.UpdateThresholds(ctx, userID, thresholds); err != nil {
		h.logSettingsAudit(c, userID, &SettingsAuditEvent{
			Action:  "update",
			Section: "thresholds",
			Changes: map[string]interface{}{
				"riskWarn":    thresholds.RiskWarn,
				"riskCrit":    thresholds.RiskCrit,
				"thermalWarn": thresholds.ThermalWarn,
				"thermalCrit": thresholds.ThermalCrit,
				"bufferWarn":  thresholds.BufferWarn,
				"bufferCrit":  thresholds.BufferCrit,
			},
			Success: false,
			Error:   err.Error(),
		})
		h.presenter.InternalError(c, "failed to update thresholds")
		return
	}

	h.logSettingsAudit(c, userID, &SettingsAuditEvent{
		Action:  "update",
		Section: "thresholds",
		Changes: map[string]interface{}{
			"riskWarn":    thresholds.RiskWarn,
			"riskCrit":    thresholds.RiskCrit,
			"thermalWarn": thresholds.ThermalWarn,
			"thermalCrit": thresholds.ThermalCrit,
			"bufferWarn":  thresholds.BufferWarn,
			"bufferCrit":  thresholds.BufferCrit,
		},
		Success: true,
	})

	h.presenter.OK(c, thresholds)
}

// GetNotifications handles GET /v1/auth/me/notifications.
// @Summary      Get notification settings
// @Description  Returns the current user's notification settings
// @Tags         settings
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.NotificationSettings  "notification settings"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/notifications [get]
func (h *SettingsHandler) GetNotifications(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	notifications, err := h.userRepo.GetNotifications(ctx, userID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get notifications")
		return
	}

	redactNotificationSecrets(notifications)
	h.presenter.OK(c, notifications)
}

// NotificationUpdateRequest is the PATCH body. The generated
// openapi.NotificationUpdateRequest cannot express a partial update (its scalar
// fields are values, not pointers), so the handler binds this pointer form and
// the openapi DTO is kept only as the documented shape.
type NotificationUpdateRequest struct {
	Enabled      *bool                            `json:"enabled,omitempty"`
	Channels     *[]string                        `json:"channels,omitempty"`
	Email        *userdomain.EmailNotifications   `json:"email,omitempty"`
	Push         *userdomain.PushNotifications    `json:"push,omitempty"`
	Webhook      *userdomain.WebhookNotifications `json:"webhook,omitempty"`
	Slack        *SlackNotificationInput          `json:"slack,omitempty"`
	EmailAddress *string                          `json:"emailAddress,omitempty"`
}

// SlackNotificationInput is the client-settable part of the Slack channel.
type SlackNotificationInput struct {
	ChannelID   *string `json:"channelId,omitempty"`
	ChannelName *string `json:"channelName,omitempty"`
	Connected   *bool   `json:"connected,omitempty"`
}

// UpdateNotifications handles PATCH /v1/auth/me/notifications.
// @Summary      Update notification settings
// @Description  Updates the current user's notification settings
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.NotificationUpdateRequest  true  "notification updates"
// @Success      200  {object}  openapi.NotificationSettings  "updated notification settings"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid body"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/notifications [patch]
func (h *SettingsHandler) UpdateNotifications(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	var req NotificationUpdateRequest
	if err = c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid JSON body")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	// Get current notifications.
	notifications, err := h.userRepo.GetNotifications(ctx, userID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get current notifications")
		return
	}

	// Apply updates.
	applyNotificationScalars(notifications, &req)

	if req.EmailAddress != nil {
		address, ok := h.resolveNotificationEmail(c, *req.EmailAddress)
		if !ok {
			return
		}
		notifications.EmailAddress = address
	}

	applySlackUpdate(notifications, req.Slack)

	// Validate webhook URL if enabled.
	if notifications.Webhook.Enabled && notifications.Webhook.URL == "" {
		h.presenter.BadRequest(c, "webhook URL is required when webhook is enabled")
		return
	}

	// Track changes for audit.
	changes := map[string]interface{}{
		"enabled":  notifications.Enabled,
		"channels": notifications.Channels,
	}

	// Save updated notifications.
	if err = h.userRepo.UpdateNotifications(ctx, userID, notifications); err != nil {
		h.logSettingsAudit(c, userID, &SettingsAuditEvent{
			Action:  "update",
			Section: "notifications",
			Changes: changes,
			Success: false,
			Error:   err.Error(),
		})
		h.presenter.InternalError(c, "failed to update notifications")
		return
	}

	// Log successful update.
	h.logSettingsAudit(c, userID, &SettingsAuditEvent{
		Action:  "update",
		Section: "notifications",
		Changes: changes,
		Success: true,
	})

	redactNotificationSecrets(notifications)
	h.presenter.OK(c, notifications)
}

// redactNotificationSecrets removes credentials the server must hold but the
// client never needs. A read-scoped API key must not be able to recover them.
func redactNotificationSecrets(notifications *userdomain.NotificationSettings) {
	if notifications == nil {
		return
	}
	notifications.Slack.AccessToken = ""
	notifications.Webhook.Secret = ""
}

// applyNotificationScalars copies the plain toggle fields of an update onto the
// stored settings. A nil field means "not supplied".
func applyNotificationScalars(notifications *userdomain.NotificationSettings, req *NotificationUpdateRequest) {
	if req.Enabled != nil {
		notifications.Enabled = *req.Enabled
	}
	if req.Channels != nil {
		notifications.Channels = *req.Channels
	}
	if req.Email != nil {
		notifications.Email = *req.Email
	}
	if req.Push != nil {
		notifications.Push = *req.Push
	}
	if req.Webhook != nil {
		notifications.Webhook = *req.Webhook
	}
}

// applySlackUpdate copies the Slack fields that were supplied.
func applySlackUpdate(notifications *userdomain.NotificationSettings, slack *SlackNotificationInput) {
	if slack == nil {
		return
	}
	if slack.ChannelID != nil {
		notifications.Slack.ChannelID = *slack.ChannelID
	}
	if slack.ChannelName != nil {
		notifications.Slack.ChannelName = *slack.ChannelName
	}
	if slack.Connected != nil {
		notifications.Slack.Connected = *slack.Connected
	}
}

// resolveNotificationEmail validates a custom notification address and reports the
// value to store. An empty input clears the address and falls back to the account
// email.
//
// ok is false when the request has already been answered with a 400, so the caller
// returns immediately rather than writing a value it could not validate.
func (h *SettingsHandler) resolveNotificationEmail(c *gin.Context, raw string) (string, bool) {
	address := strings.TrimSpace(raw)
	if address == "" {
		return "", true
	}

	// Strict, server-side validation: the address must be a real, deliverable
	// mailbox, not just well-formed. Format + disposable checks first, then an MX
	// lookup on the domain. The client cannot be trusted to have validated this.
	normalized, validateErr := infraauth.ValidateEmail(address)
	if validateErr != nil {
		h.presenter.BadRequest(c, "invalid notification email address")

		return "", false
	}

	result := userdomain.ValidateEmailFull(normalized, userdomain.StrictMailboxValidator())
	if !result.Valid {
		message := "invalid notification email address"
		if len(result.Errors) > 0 {
			message = result.Errors[0].Message
		}
		h.presenter.BadRequest(c, message)

		return "", false
	}

	return normalized, true
}

// WebhookTestRequest represents webhook test request.
type WebhookTestRequest struct {
	URL string `json:"url" binding:"required"`
}

// TestWebhook handles POST /v1/auth/me/notifications/webhook/test.
// @Summary      Test webhook
// @Description  Sends a test payload to the configured webhook URL and reports the result
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.WebhookTestRequest  true  "webhook URL to test"
// @Success      200  {object}  openapi.WebhookTestResult  "webhook test result"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/notifications/webhook/test [post]
func (h *SettingsHandler) TestWebhook(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	var req WebhookTestRequest
	if err = c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid JSON body")
		return
	}

	// Validate URL.
	if req.URL == "" {
		h.presenter.BadRequest(c, "url is required")
		return
	}

	// Validate URL format and block SSRF (private/internal IPs).
	if validateErr := webhook.ValidateURL(req.URL); validateErr != nil {
		h.presenter.BadRequest(c, "invalid webhook URL: "+validateErr.Error())
		return
	}

	// Test webhook with a ping.
	start := time.Now()
	client := &http.Client{Timeout: 10 * time.Second}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	reqCtx, cancelReq := context.WithTimeout(ctx, 10*time.Second)
	defer cancelReq()

	httpReq, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, req.URL, bytes.NewBufferString(`{"type":"test","message":"Vyzorix webhook test"}`))
	if reqErr != nil {
		h.presenter.BadRequest(c, "failed to create request")
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", "Vyzorix-WebhookTest/1.0")

	resp, err := client.Do(httpReq)
	responseTime := time.Since(start).Milliseconds()

	// Log webhook test attempt.
	h.logSettingsAudit(c, userID, &SettingsAuditEvent{
		Action:  "webhook_test",
		Section: "notifications",
		Changes: map[string]interface{}{
			"url":          req.URL,
			"responseTime": responseTime,
		},
		Success: err == nil && resp != nil && resp.StatusCode >= 200 && resp.StatusCode < 300,
	})

	if err != nil {
		h.presenter.OK(c, openapi.WebhookTestResult{
			Success:      false,
			Error:        "webhook_timeout",
			Message:      "Webhook did not respond within 10 seconds",
			ResponseTime: int64Ptr(responseTime),
		})
		return
	}

	// Close body and check status.
	if resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}

	if resp != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		h.presenter.OK(c, openapi.WebhookTestResult{
			Success:      true,
			StatusCode:   resp.StatusCode,
			ResponseTime: int64Ptr(responseTime),
		})
	} else {
		statusCode := 0
		if resp != nil {
			statusCode = resp.StatusCode
		}
		h.presenter.OK(c, openapi.WebhookTestResult{
			Success:      false,
			Error:        "webhook_failed",
			StatusCode:   statusCode,
			ResponseTime: int64Ptr(responseTime),
			Message:      "Webhook returned non-2xx status",
		})
	}
}

// RotateWebhookSecret handles POST /v1/auth/me/notifications/webhook/rotate.
// @Summary      Rotate webhook secret
// @Description  Generates a new webhook signing secret. The new secret is only returned once
// @Tags         settings
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.WebhookSecretResult  "new webhook secret"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/notifications/webhook/rotate [post]
func (h *SettingsHandler) RotateWebhookSecret(c *gin.Context) {
	userID, err := h.getUserFromSession(c)
	if err != nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	secret, err := h.userRepo.RotateWebhookSecret(ctx, userID)
	if err != nil {
		h.logSettingsAudit(c, userID, &SettingsAuditEvent{
			Action:  "webhook_rotate",
			Section: "notifications",
			Success: false,
			Error:   err.Error(),
		})
		h.presenter.InternalError(c, "failed to rotate webhook secret")
		return
	}

	// Log successful rotation.
	h.logSettingsAudit(c, userID, &SettingsAuditEvent{
		Action:  "webhook_rotate",
		Section: "notifications",
		Success: true,
	})

	h.presenter.OK(c, openapi.WebhookSecretResult{
		Secret: secret,
	})
}

// GetPreferences handles GET /v1/auth/me/preferences.
// @Summary      Get user preferences
// @Description  Returns the current user's UI preferences
// @Tags         settings
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.PreferencesResult  "preferences"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/preferences [get]
func (h *SettingsHandler) GetPreferences(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}
	prefs, err := h.settingsService.GetPreferences(c.Request.Context(), user.ID)
	if err != nil {
		h.presenter.InternalError(c, "failed to get preferences")
		return
	}
	// The resolved theme is the cascade's output (user > org > default). It is
	// returned alongside the raw preferences so the client applies the effective
	// theme without needing to read org settings, which it cannot.
	resolved, err := h.settingsService.ResolveTheme(c.Request.Context(), user.ID, middleware.GetOrganizationID(c))
	if err != nil {
		h.presenter.InternalError(c, "failed to resolve theme")
		return
	}
	// The whole effective set, so a client applies the cascade for every key
	// without reading the organisation's settings (which a non-admin cannot).
	// Each value carries the tier that supplied it, so the client can say why a
	// value is what it is instead of guessing.
	effective, err := h.settingsService.ResolvePreferences(c.Request.Context(), user.ID, middleware.GetOrganizationID(c))
	if err != nil {
		h.presenter.InternalError(c, "failed to resolve preferences")
		return
	}
	flat := make(map[string]string, len(effective))
	sources := make(map[string]openapi.PreferenceValue, len(effective))
	for k, v := range effective {
		if str, ok := v.Value.(string); ok {
			flat[k] = str
		}
		sources[k] = openapi.PreferenceValue{Value: v.Value, Source: string(v.Source), Enforced: v.Enforced}
	}

	h.presenter.OK(c, openapi.PreferencesResult{Preferences: prefs, Theme: resolved, Resolved: flat, Sources: sources})
}

// UpdatePreferences handles PATCH /v1/auth/me/preferences.
// @Summary      Update user preferences
// @Description  Updates the current user's UI preferences
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.PreferencesResult  true  "preference updates"
// @Success      200  {object}  openapi.PreferencesResult  "updated preferences"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid body"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /me/preferences [patch]
func (h *SettingsHandler) UpdatePreferences(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}
	// The documented body is PreferencesResult ({ "preferences": { ... } }), which
	// is what the client sends. Unwrap the inner map before handing it to the
	// service, which merges flat keys — binding the envelope directly would store
	// a nested "preferences" key and the change would never apply.
	var req openapi.PreferencesResult
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid JSON body")
		return
	}
	updates := req.Preferences
	if updates == nil {
		updates = map[string]any{}
	}
	prefs, err := h.settingsService.UpdatePreferences(c.Request.Context(), user.ID, updates)
	if err != nil {
		if errors.Is(err, auth.ErrValidationError) {
			h.presenter.BadRequest(c, "invalid preference value")
			return
		}
		h.presenter.InternalError(c, "failed to update preferences")
		return
	}
	h.presenter.OK(c, openapi.PreferencesResult{Preferences: prefs})
}
