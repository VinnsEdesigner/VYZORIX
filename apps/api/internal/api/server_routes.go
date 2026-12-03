package api

import (
	"context"
	"net/http"
	"net/http/pprof"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/diagnostics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"

	"github.com/gin-gonic/gin"
)

// skipIfMissingTrue opts a route group into OrganizationContext without
// requiring an organization, for routes that are valid with none (a caller who
// has not created or selected one yet).
var skipIfMissingTrue = true

// skipIfMissing is the pointer form the middleware constructor takes.
var skipIfMissing = &skipIfMissingTrue

// setupRoutes configures all API routes on the Gin engine.
func (s *Server) setupRoutes() {
	s.engine.HandleMethodNotAllowed = true
	s.setupGlobalMiddleware()
	s.setupStaticRoutes()
	s.setupPublicRoutes()
	s.setupAuthenticatedRoutes()
	// Note: setupDashboardRoutes is called within setupAuthenticatedRoutes.
	s.setupMethodHandlers()
}

// idempotencyMiddleware returns the idempotency middleware if repository is configured.
// This middleware is applied globally to all /v1 tenant routes.
func (s *Server) idempotencyMiddleware() gin.HandlerFunc {
	if s.idempotencyRepo == nil {
		return func(c *gin.Context) { c.Next() }
	}

	config := middleware.IdempotencyConfig{
		Repository:   s.idempotencyRepo,
		HeaderName:   "X-Idempotency-Key",
		PathPrefixes: []string{"/v1/", "/api/v1/"},
		ExcludedPaths: []string{
			// Auth endpoints - should not be idempotent.
			"/v1/auth/login",
			"/v1/auth/register",
			"/v1/auth/csrf-token",
			"/v1/auth/refresh",
			"/v1/auth/logout",
			// Health/metrics endpoints.
			"/health",
			"/healthz",
			"/metrics",
		},
		TTL:     24 * time.Hour,
		Enabled: true,
	}
	return middleware.GinIdempotency(config)
}

// deviceIdempotencyMiddleware returns the idempotency middleware for device routes.
// These are separate from tenant routes and have their own auth mechanism (HMAC).
func (s *Server) deviceIdempotencyMiddleware() gin.HandlerFunc {
	if s.idempotencyRepo == nil {
		return func(c *gin.Context) { c.Next() }
	}

	config := middleware.IdempotencyConfig{
		Repository: s.idempotencyRepo,
		HeaderName: "X-Idempotency-Key",
		Paths: []string{
			"/v1/device/inbox",
		},
		PathPrefixes: []string{"/v1/device/", "/v1/command/"},
		ExcludedPaths: []string{
			"/v1/device/status",
			"/v1/device/count",
		},
		TTL:     24 * time.Hour,
		Enabled: true,
	}
	return middleware.GinIdempotency(config)
}

func (s *Server) setupGlobalMiddleware() {
	s.engine.Use(s.mwFactory.Tracing())
	s.engine.Use(middleware.AuditContext())
	s.engine.Use(s.mwFactory.Logger())
	s.engine.Use(s.mwFactory.CORS())
	s.engine.Use(s.mwFactory.SecurityHeaders())
	s.engine.Use(s.mwFactory.BodySizeLimit())
	// Request deadline. Runs after body-size limiting (so oversized bodies are
	// rejected before the buffered handler starts) and before the rest of the
	// chain. The timeout writer streams rather than buffers on hijack (WebSocket),
	// flush (SSE) and large responses, so no per-path streaming exceptions are
	// needed; /health, /healthz and /metrics bypass the deadline by default.
	s.engine.Use(middleware.GinTimeout(middleware.TimeoutConfig{
		DefaultTimeout: 30 * time.Second,
	}))
	s.engine.Use(s.mwFactory.DisableTrace())
	s.engine.Use(s.mwFactory.DisableConnect())
	s.engine.Use(s.mwFactory.ErrorHandler())

	// Apply API key authentication to all routes except /health and /healthz.
	// Public paths handled internally by TenantAPIKeyAuth.
}

func (s *Server) setupStaticRoutes() {
	s.engine.Static("/assets", filepath.Join(s.config.PublicDir, "assets"))
	// Uploaded profile avatars. Public (an <img> carries no auth header) and
	// served straight from disk; the random filename is the only thing standing
	// between a URL and the image, so the directory holds nothing sensitive.
	s.engine.Static("/avatars", filepath.Join(s.config.PublicDir, "avatars"))

	// /health - public, simple health check with JSON response.
	s.engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	// /healthz - server access token protected (INFRASTRUCTURE-protected).
	// Requires X-Vyzorix-Token header with valid TokenSecret.
	auth := middleware.Authenticator{
		ServerAPIToken:    s.config.ServerAPIToken,
		DevelopmentBypass: s.config.Env != "production",
	}
	s.engine.GET("/healthz", auth.Middleware(), s.healthHandler)

	if s.metricsHandler != nil && s.config.MetricsEnabled {
		// Scrape access control: loopback by default, plus an optional bearer
		// scrape token and/or a source CIDR allowlist for an external Prometheus.
		s.engine.GET("/metrics",
			middleware.MetricsAccess(middleware.MetricsAccessConfig{
				Token:         s.config.MetricsToken,
				AllowedCIDRs:  s.config.MetricsAllowedCIDRs,
				AllowLoopback: true,
			}),
			s.metricsHandler.Handle,
		)
	}
	s.engine.GET("/api/v1/version", s.versionHandler)
	s.engine.GET("/api/v1/changelog", s.changelogHandler)
	s.engine.GET("/api/v1/apk/*name", s.apkHandler)
	// HEAD too: the handler supports it, and a client uses it to learn an APK's
	// size before downloading tens of megabytes. Registering only GET left the
	// HEAD branch in serveAPK unreachable and answered HEAD with 400.
	s.engine.HEAD("/api/v1/apk/*name", s.apkHandler)
	s.engine.GET("/bin/*name", s.binHandler)
	s.engine.HEAD("/bin/*name", s.binHandler)
	s.engine.GET("/api/v1/check-update", s.updaterHandler.CheckUpdate)
	s.engine.POST("/api/v1/download-progress", s.updaterHandler.DownloadProgress)
	// The read half of the report endpoint, so a user can ask how far along a
	// device's update is rather than the server only logging it.
	s.engine.GET("/api/v1/download-progress/:deviceId", s.updaterHandler.GetDownloadProgress)
	// Also register at /v1/ without the /api prefix so requests forwarded.
	// by the proxy (which strips /api) resolve to the correct handler.
	s.engine.GET("/v1/version", s.versionHandler)
	s.engine.GET("/v1/changelog", s.changelogHandler)
	s.engine.GET("/v1/apk/*name", s.apkHandler)
	s.engine.HEAD("/v1/apk/*name", s.apkHandler)
	s.engine.GET("/v1/check-update", s.updaterHandler.CheckUpdate)
	s.engine.POST("/v1/download-progress", s.updaterHandler.DownloadProgress)
	s.engine.GET("/v1/download-progress/:deviceId", s.updaterHandler.GetDownloadProgress)
}

func (s *Server) setupPublicRoutes() {
	public := s.engine.Group("")
	public.Use(s.rateLimiter.Middleware())
	public.GET("/", s.dashboardHandler)
	s.setupAuthRoutes(public)
	s.setupDevicePublicRoutes(public)

	// A git provider has no session or API key, so the push receiver is public. Its
	// authentication is the HMAC signature the handler verifies.
	s.setupProvisioningWebhookRoute(public)
}

func (s *Server) setupAuthRoutes(public *gin.RouterGroup) {
	authGroup := public.Group("/v1/auth")

	// Public CSRF token endpoint - must be before CSRF middleware.
	// This generates a CSRF token for public endpoints (login, register).
	if s.csrfProtector != nil {
		authGroup.GET("/csrf-token", func(c *gin.Context) {
			token, err := s.csrfProtector.GetTokenForPublicEndpoint(c)
			if err != nil {
				_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "Failed to generate CSRF token"))

				return
			}
			c.JSON(http.StatusOK, gin.H{
				"csrf_token": token,
			})
		})
	}

	if s.ipIntelligence != nil {
		authGroup.Use(s.ipIntelligence.Middleware())
	}
	authGroup.Use(s.mwFactory.PreventUserEnum())
	if s.lockout != nil && s.lockout.IsEnabled() {
		authGroup.Use(s.mwFactory.Lockout())
	}
	if s.csrfProtector != nil && s.csrfProtector.Config.Enabled {
		authGroup.Use(s.mwFactory.CSRF())
	}
	if s.turnstileVerifier != nil && s.turnstileVerifier.Config.Enabled {
		authGroup.Use(s.mwFactory.Turnstile())
	}
	s.authHandlers.RegisterRoutes(authGroup, s.cookieAuth, s.authLimiter.Middleware())
}

func (s *Server) setupDevicePublicRoutes(public *gin.RouterGroup) {
	// DEPRECATED: /v1/device/register removed. Use /v1/device/inbox for new registration flow.
	public.GET("/v1/device/:imei/status", s.deviceStatusHandler.Handle)

	// Apply idempotency middleware to device routes.
	devicePublicGroup := public.Group("/v1/device")
	devicePublicGroup.Use(s.deviceIdempotencyMiddleware())

	// Public inbox endpoint - device submits registration request.
	if s.inboxHandler != nil {
		devicePublicGroup.POST("/inbox", s.inboxHandler.CreateInboxRequest)
	}

	// Keypair enrollment. Public by necessity: a freshly installed device has no
	// credential yet, so there is nothing to authenticate with. Safety rests on
	// the pairing code's entropy, TTL, single-use rule and the public group's rate
	// limiting. and.
	if s.enrollHandler != nil {
		devicePublicGroup.POST("/enroll", s.enrollHandler.Enroll)
	}
}

func (s *Server) setupAuthenticatedRoutes() {
	public := s.engine.Group("")
	r := public.Group("/v1")

	// TENANT routes: Session OR API Key + Scope.
	// These are routes that users access with their session or API keys.
	tenantGroup := r.Group("")
	// Authenticated traffic is a browser's normal request stream, not a login attempt:
	// it gets its own bucket so a busy page load cannot exhaust the auth budget.
	tenantGroup.Use(s.tenantLimiter.Middleware())
	tenantGroup.Use(s.cookieAuth.Middleware())
	if s.revocationList != nil {
		tenantGroup.Use(middleware.AuthRevocationMiddleware(s.revocationList))
	}
	// Apply API key authentication middleware for TENANT paths.
	// This allows both session auth AND API key auth for tenant endpoints.
	if s.tenantAPIKeyAuth != nil {
		tenantGroup.Use(s.tenantAPIKeyAuth.Middleware())
		// Apply scope enforcement middleware - ensures API keys respect their scope.
		tenantGroup.Use(s.tenantAPIKeyAuth.ScopeEnforcement(middleware.MethodToScope))
		// Apply API key rate limiting after auth.
		if s.apiKeyRateLimiter != nil {
			tenantGroup.Use(middleware.APIKeyRateLimitMiddleware(s.apiKeyRateLimiter))
		}
	}

	// Apply idempotency middleware globally to all /v1 routes.
	// This provides automatic idempotency for all POST/PUT/PATCH requests.
	tenantGroup.Use(s.idempotencyMiddleware())

	// Stamp the authenticated actor onto the request context so services that audit
	// below the handler layer attribute the entry to a person rather than to nobody.
	tenantGroup.Use(middleware.AuditContext())

	// Verify per-session HMAC request signatures on tenant routes.
	// This runs after cookie/API-key auth so the session is available.
	tenantGroup.Use(middleware.SessionSignatureMiddleware(s.sessionSignatureVerifier))

	s.setupDashboardRoutes(tenantGroup)
	s.setupDeviceInboxRoutes(tenantGroup)
	s.setupDevicesRoutes(tenantGroup)
	s.setupCommandManagementRoutes(tenantGroup)
	s.setupTelemetryRoutes(tenantGroup)
	s.setupConnectionsRoutes(tenantGroup)
	s.setupUpdatesRoutes(tenantGroup)
	s.setupDiagnosticsRoutes(tenantGroup)
	s.setupSearchRoutes(tenantGroup)
	s.setupAlertRoutes(tenantGroup)
	s.setupNotificationRoutes(tenantGroup)
	s.setupServiceAccountRoutes(tenantGroup)
	s.setupAnnotationRoutes(tenantGroup)
	s.setupConfigVersionRoutes(tenantGroup)

	// Channel subscription routes: live channels (stream/<org>/<scope>).
	s.setupChannelRoutes(tenantGroup)

	// Account reads and profile/settings writes accept a session or a personal
	// API key; the key's read/write ceiling is applied by the tenant scope guard.
	s.setupAccountRoutes(tenantGroup)

	// Key management stays session-only: a leaked key must not mint more keys.
	s.setupAPIKeysRoutes(tenantGroup)

	// Session management routes: Auth + Org required for org-scoped session management.
	s.setupSessionsRoutes(tenantGroup)

	// Client credentials routes: Auth + Org required for org-scoped API key management.
	s.setupClientCredentialsRoutes(tenantGroup)

	// Organization routes: Session required (users, invitations, members).
	s.setupOrganizationRoutes(tenantGroup)

	// Provisioning (GitOps) routes: org-scoped, guarded by provisioning.read /
	// provisioning.write. The group is registered only when the handler is
	// wired, so an unwired deployment simply has no provisioning surface.
	s.setupProvisioningRoutes(tenantGroup)

	// Global activity log: personal scope needs no organisation; organization scope
	// needs audit.read in the caller's org.
	s.setupLogsRoutes(tenantGroup)

	// Instance routes: Session required, deployment-scoped (InstanceRole).
	s.setupInstanceRoutes(tenantGroup)

	// ADMIN routes: SuperAdmin session required (NO API key auth).
	// These require valid session AND SuperAdmin role.
	s.setupAdminRoutes(tenantGroup)

	// DEVICE routes: HMAC authentication only (no session/API key).
	// These are device-initiated requests that use HMAC signatures.
	// Note: /command and /fcm-token require HMAC, but /count and /:imei are user endpoints.
	s.setupDeviceSignedRoutes(r)
	s.setupDeviceManagementRoutes(tenantGroup)

	s.setupDeployRoutes(tenantGroup)

	// The manifest schema is public, so it is registered on the /v1 group rather
	// than the authenticated tenant group.
	s.setupDeploySchemaRoute(r)
}

// setupDeployRoutes registers the deploy surface (
// ).
//
// The user endpoints live on the tenant group, so they take a session or an
// API key plus the org context. The device's own secret fetch is registered on
// the device-signed group in setupDeviceSignedRoutes, because it is the device,
// not a user, that asks for its ciphertext.
func (s *Server) setupDeployRoutes(tenantGroup *gin.RouterGroup) {
	if s.deployHandler == nil {
		return
	}

	// A deploy credential authenticates a CI client with no session. It is applied
	// to the user group only, and it sets the org from the credential so the
	// client cannot move it with a header.
	deployGroup := tenantGroup.Group("/deploy")
	deployGroup.Use(middleware.DeployCredentialAuth(s.resolveDeployCredential))
	// After the credential middleware, so the org a credential carries is the
	// server-resolved org a client header is checked against rather than a value
	// the client chose.
	deployGroup.Use(middleware.NewOrganizationContext(nil).Middleware())

	deployGroup.POST("", s.deployHandler.Deploy)

	// Registered before /:imei: gin 1.9 allows a static sibling of a param route, and
	// the static wins for this path, so whoami is never read as a device id.
	deployGroup.GET("/whoami", s.deployHandler.Identity)
	deployGroup.GET("/:imei", s.deployHandler.Current)
	deployGroup.GET("/:imei/document", s.deployHandler.Document)

	deployGroup.POST("/:imei/credentials", s.deployHandler.MintCredential)
	deployGroup.GET("/:imei/credentials", s.deployHandler.ListCredentials)
	deployGroup.DELETE("/:imei/credentials/:id", s.deployHandler.RevokeCredential)

	deployGroup.POST("/:imei/secrets/:app", s.deployHandler.SetSecret)
	deployGroup.GET("/:imei/secrets/:app", s.deployHandler.ListSecrets)
	deployGroup.DELETE("/:imei/secrets/:app/:key", s.deployHandler.UnsetSecret)
}

// setupDeploySchemaRoute registers the manifest schema, unauthenticated.
// It is "published": the CLI validates a manifest against it before it has any
// credential, and the schema is identical for every tenant, so requiring a session
// would only make the CLI carry one to fetch a public document.
func (s *Server) setupDeploySchemaRoute(public *gin.RouterGroup) {
	if s.deployHandler == nil {
		return
	}

	// Registered on the public /v1 group, beside the tenant group rather than
	// inside it, so no auth middleware runs.
	public.GET("/deploy/schema/:version", s.deployHandler.Schema)

	// The build-recipe schema is public for the same reason.
	public.GET("/deploy/build-schema/:version", s.deployHandler.BuildSchema)
}

// resolveDeployCredential resolves a presented deploy credential to the device
// and org it is scoped to. It is a thin adapter over the credential service so
// the middleware does not import the deploy package.
func (s *Server) resolveDeployCredential(ctx context.Context, secret string) (middleware.DeployCredentialIdentity, bool) {
	if s.deployCredentials == nil {
		return middleware.DeployCredentialIdentity{}, false
	}

	credential, err := s.deployCredentials.Authenticate(ctx, secret)
	if err != nil {
		return middleware.DeployCredentialIdentity{}, false
	}

	return middleware.DeployCredentialIdentity{
		DeviceID:  credential.DeviceID,
		OrgID:     credential.OrgID,
		CreatedBy: credential.CreatedBy,
	}, true
}

func (s *Server) setupDashboardRoutes(r ...*gin.RouterGroup) {
	var router *gin.RouterGroup
	if len(r) > 0 {
		router = r[0]
	} else {
		router = s.engine.Group("/v1")
	}

	// Dashboard routes require organization context for multi-tenant isolation.
	dashboard := router.Group("/dashboard")
	dashboard.Use(middleware.NewOrganizationContext(nil).Middleware())
	dashboard.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())

	dashboard.GET("/devices", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.Handle)
	// Interactive terminal. Gated on shell.execute, which is granted separately
	// from command.execute: a shell is arbitrary, stateful code execution. The
	// rate limiter is the tightest in this file because opening a shell is the
	// most sensitive dashboard action, and the handler additionally enforces the
	// PTY_SESSION_OPEN critical tier (MFA + confirmation token).
	if s.userTerminalHandler != nil {
		dashboard.GET("/device/:imei/terminal",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.dashboardRateLimiter.TerminalOpenLimit(),
			s.userTerminalHandler.Handle)
	}

	// Terminal session recordings. Gated on shell.execute too: a recording shows
	// everything that appeared on the terminal, so reading one is as sensitive as
	// opening the session.
	if s.recordingHandler != nil && s.recordingHandler.Enabled() {
		dashboard.GET("/device/:imei/recordings/:sessionId",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.dashboardRateLimiter.TerminalOpenLimit(),
			s.recordingHandler.Handle)
	}
	dashboard.GET("/devices/operator", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.ListByUser)
	if s.commandHistoryHandler != nil {
		s.commandHistoryHandler.RegisterRoutes(dashboard, s.dashboardRateLimiter)
	}
	if s.deviceLogsHandler != nil {
		s.deviceLogsHandler.RegisterRoutes(dashboard, s.dashboardRateLimiter)
	}

	// Device events history endpoints.
	if s.deviceEventsHandler != nil {
		dashboard.GET("/device/:imei/events", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceEventsHandler.GetEvents)
		dashboard.GET("/events/recent", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceEventsHandler.GetRecentEvents)
		dashboard.GET("/events/types/:type", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceEventsHandler.GetEventsByType)
		dashboard.GET("/events/:id", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceEventsHandler.GetEventByID)
	}

	if s.deviceMetricsHandler != nil {
		dashboard.Use(s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeOrg)))
		s.deviceMetricsHandler.RegisterMetricsRoutes(dashboard, s.dashboardRateLimiter)
	}
	if s.deviceTelemetryHandler != nil {
		dashboard.Use(s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)))
		s.deviceTelemetryHandler.RegisterTelemetryRoutes(dashboard, s.dashboardRateLimiter)
	}
	if s.dashboardStatsHandler != nil {
		dashboard.Use(s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeOrg)))
		s.dashboardStatsHandler.RegisterRoutes(dashboard, s.memberHandler.MembershipChecker())
	}
}

func (s *Server) setupAdminRoutes(r *gin.RouterGroup) {
	// SuperAdmin-only client management routes (scoped under organization).
	adminClients := r.Group("/admin/clients")
	adminClients.Use(middleware.NewOrganizationContext(nil).Middleware())
	adminClients.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	adminClients.Use(middleware.RequireSuperAdmin())
	adminClients.GET("", s.adminClientsHandler.List)
	adminClients.GET("/:clientId", s.adminClientsHandler.Get)
	adminClients.PATCH("/:clientId", s.adminClientsHandler.Update)
	adminClients.DELETE("/:clientId", s.adminClientsHandler.Delete)
	adminClients.POST("/:clientId/rotate-key", s.adminClientsHandler.RotateKey)

	// Super admin API key management routes (scoped under organization).
	if s.superAdminAPIKeys != nil {
		adminAPIKeys := r.Group("/admin/api-keys")
		adminAPIKeys.Use(middleware.NewOrganizationContext(nil).Middleware())
		adminAPIKeys.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		adminAPIKeys.Use(middleware.RequireSuperAdmin())
		s.superAdminAPIKeys.RegisterRoutes(adminAPIKeys)
	}

	// Admin diagnostic + update routes (super_admin, no org scope needed).
	// Guarded individually: a deployment without a DB never builds these
	// handlers, and registering a nil handler panics on request.
	//
	// OrganizationContext is required even though these routes are not org-scoped:
	// RequireSuperAdmin reads the org from the context to decide whether the caller
	// is a super admin of it, so without this middleware the group always answered
	// 400 "Organization ID is required for admin access" and support-bundle /
	// updates-check / pprof were unreachable.
	adminDiag := r.Group("/admin")
	adminDiag.Use(s.cookieAuth.Middleware())
	adminDiag.Use(middleware.NewOrganizationContext(nil).Middleware())
	adminDiag.Use(middleware.RequireSuperAdmin())
	{
		if s.supportBundleHandler != nil {
			adminDiag.GET("/support-bundle", s.supportBundleHandler.GetBundle)
		}
		if s.updateCheckerHandler != nil {
			adminDiag.GET("/updates/check", s.updateCheckerHandler.Check)
		}
		s.registerPprofRoutes(adminDiag)
	}
}

// registerPprofRoutes exposes the net/http/pprof handlers for profiling a live
// instance (heap, goroutine, allocs, block, mutex, CPU, trace).
//
// Disabled unless ENABLE_PPROF=true. When enabled the routes sit behind the admin
// group's cookie auth + super-admin check and need the same X-Organization-ID
// context as the other /admin routes, so a profile is never reachable
// anonymously. Profiling is off by default deliberately: a heap or CPU profile is
// a read of process memory.
//
// Usage (with a super-admin session and the org header):
//
//	go tool pprof http://host/v1/admin/pprof/heap
//	go tool pprof http://host/v1/admin/pprof/profile?seconds=30
//	curl -H 'X-Organization-ID: <org>' .../v1/admin/pprof/goroutine?debug=1
func (s *Server) registerPprofRoutes(admin *gin.RouterGroup) {
	if !s.config.EnablePprof {
		return
	}

	pprofGroup := admin.Group("/pprof")
	pprofGroup.GET("/", gin.WrapF(pprof.Index))
	pprofGroup.GET("/cmdline", gin.WrapF(pprof.Cmdline))
	pprofGroup.GET("/profile", gin.WrapF(pprof.Profile))
	pprofGroup.GET("/symbol", gin.WrapF(pprof.Symbol))
	pprofGroup.POST("/symbol", gin.WrapF(pprof.Symbol))
	pprofGroup.GET("/trace", gin.WrapF(pprof.Trace))
	// Named profiles: allocs, block, goroutine, heap, mutex, threadcreate.
	pprofGroup.GET("/:profile", func(c *gin.Context) {
		pprof.Handler(c.Param("profile")).ServeHTTP(c.Writer, c.Request)
	})

	s.log.Warn("pprof profiling endpoints enabled", "path", "/v1/admin/pprof", "note", "super-admin only")
}

// setupDeviceSignedRoutes registers the routes a *device* calls, authenticated by
// its own keypair signature.
//
// These are separate from the user routes below because the two have different
// credentials, and chaining both authenticators on one group broke both: a device
// has no API-client id/secret, so RequestSigningMiddleware refused every device
// request before requireHMAC ever ran; and a user's session has no device
// private key, so requireHMAC would refuse every user request. One
// authenticator per transport, chosen by who is calling.
func (s *Server) setupDeviceSignedRoutes(r *gin.RouterGroup) {
	deviceSigned := r.Group("/device")
	deviceSigned.Use(s.requireHMAC())
	deviceSigned.Use(s.deviceIdempotencyMiddleware())

	// The device refreshes its own push token.
	deviceSigned.PATCH("/:imei/fcm-token",
		middleware.ValidationMiddleware(&middleware.FCMTokenUpdateSchema{}),
		s.deviceUpdaterHandler.UpdateFCMToken,
	)

	// The device fetches its own config by version. The push at claim time is the
	// primary path; this is what a device uses when it was offline then, or when the
	// version it holds differs from the server's.
	if s.enrollHandler != nil {
		deviceSigned.GET("/:imei/config", s.enrollHandler.GetConfig)
	}

	// HTTP fallback for a device that finished a command while its WebSocket was
	// down; the primary path is the command_result frame on /:imei/stream.
	deviceSigned.POST("/:imei/command/:dispatchId/result", s.commandHandler.ReportResult)

	// The device stream. The upgrade authenticates from query parameters in the
	// upgrader, so requireHMAC skips it (see isWebSocketUpgrade).
	deviceSigned.GET("/:imei/stream", s.streamHandler.Handle)

	// The device fetches a secret's ciphertext. It is on this group because it is
	// the device, not a user, that asks; requireHMAC has already bound the
	// request to :imei, and the handler gates the key against the current config.
	if s.deployHandler != nil {
		deviceSigned.GET("/:imei/secrets/:app/:key", s.deployHandler.FetchSecret)
	}
}

// setupDeviceManagementRoutes registers the routes an *user* calls, under the
// tenant group so they get session or API-key auth plus organization context.
func (s *Server) setupDeviceManagementRoutes(r *gin.RouterGroup) {
	deviceMgmt := r.Group("/device")
	// Organization context, so every handler can scope by org. Without it the
	// handlers' GetOrganizationID returned empty and the routes 400'd.
	deviceMgmt.Use(middleware.NewOrganizationContext(nil).Middleware())
	deviceMgmt.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	// Apply idempotency middleware to all device management routes.
	deviceMgmt.Use(s.deviceIdempotencyMiddleware())
	//
	// These are user routes on the tenant group, which already authenticates with
	// a session or an API key and applies the session signature middleware. They must
	// NOT also carry the API-client request-signing middleware (X-Signature /
	// X-Client-ID): nothing in the console sends that signature, so requiring it made
	// every one of these routes unreachable from the dashboard. The device-signed
	// routes have their own group (setupDeviceSignedRoutes) and their own scheme.

	deviceMgmt.GET("/count", s.deviceListHandler.Count)
	deviceMgmt.GET("/:imei", s.deviceListHandler.GetDevice)
	deviceMgmt.POST("/:imei/command",
		s.requireStrictHMAC(),
		middleware.ValidationMiddleware(&middleware.CommandExecuteSchema{}),
		s.commandHandler.Handle,
	)
	deviceMgmt.GET("/:imei/commands/pending", s.commandHandler.GetPending)
	// Docker is a toggle, not a generic command: the device provisions the
	// on-demand assets and the read half reports the state until it is ready.
	deviceMgmt.PUT("/:imei/docker",
		s.requireStrictHMAC(),
		s.commandHandler.HandleDocker,
	)
	deviceMgmt.GET("/:imei/docker", s.commandHandler.GetDocker)
	// The wireless-debugging shell tier: one code at first setup, then a toggle.
	deviceMgmt.PUT("/:imei/shell",
		s.requireStrictHMAC(),
		s.commandHandler.HandleShell,
	)
	deviceMgmt.GET("/:imei/shell", s.commandHandler.GetShell)
	deviceMgmt.DELETE("/:imei", s.deviceUpdaterHandler.Delete)
	deviceMgmt.GET("/:imei/connection-status", s.connectionStatusHandler.GetStatus)
	deviceMgmt.POST("/:imei/disconnect", s.connectionStatusHandler.DisconnectDevice)
}

func (s *Server) setupDeviceInboxRoutes(r *gin.RouterGroup) {
	// Claiming a device is an authenticated user action, so it is registered
	// independently of the inbox handler: it needs org context and the device-write
	// scope, not the inbox scopes. phase B.
	if s.enrollHandler != nil {
		claimGroup := r.Group("/device")
		claimGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
		claimGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		claimGroup.Use(s.cookieAuth.Middleware())

		claimGroup.POST(
			"/claim",
			s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.enrollHandler.Claim,
		)
	}

	if s.inboxHandler != nil && s.deviceRegRateLimiter != nil {
		deviceInbox := r.Group("/device")

		// Authenticated inbox routes - require org context for multi-tenant isolation.
		authenticatedInbox := deviceInbox.Group("")
		authenticatedInbox.Use(middleware.NewOrganizationContext(nil).Middleware())
		authenticatedInbox.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		authenticatedInbox.Use(s.cookieAuth.Middleware())
		authenticatedInbox.Use(s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeInbox)))
		authenticatedInbox.GET("/inbox", s.deviceRegRateLimiter.InboxListLimit(), s.inboxHandler.GetInbox)
		authenticatedInbox.GET("/inbox/:imei", s.deviceRegRateLimiter.InboxGetLimit(), s.inboxHandler.GetInboxEntry)
		authenticatedInbox.PATCH("/inbox/:imei", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeInbox)), s.deviceRegRateLimiter.InboxGetLimit(), s.inboxHandler.UpdateInboxEntry)
		authenticatedInbox.POST("/inbox/:imei/ack", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeInbox)), s.deviceRegRateLimiter.InboxAckLimit(), s.inboxHandler.AckInbox)
		authenticatedInbox.POST("/inbox/:imei/resend", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeInbox)), s.deviceRegRateLimiter.InboxAckLimit(), s.inboxHandler.ResendApproval)

		// Note: POST /v1/device/inbox is already registered as public in setupDevicePublicRoutes.
		// No need to call RegisterPublicRoutes here as it would cause duplicate registration.
	}
}

func (s *Server) setupDevicesRoutes(r *gin.RouterGroup) {
	if s.devicesHandler != nil && s.deviceRegRateLimiter != nil {
		devices := r.Group("/devices")
		// All device routes require organization context for multi-tenant isolation.
		devices.Use(middleware.NewOrganizationContext(nil).Middleware())
		devices.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		// Apply rate limiting per spec.
		devices.GET("", s.deviceRegRateLimiter.DevicesListLimit(), s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.GetDevices)
		devices.GET("/:imei", s.deviceRegRateLimiter.DevicesGetLimit(), s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.GetDeviceDetail)
		devices.DELETE("/:imei", s.deviceRegRateLimiter.DevicesDeleteLimit(), s.requireScope(permission.ActionDevicesDelete, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.DeregisterDevice)

		// Device settings routes.
		if s.deviceSettingsHandler != nil {
			devices.GET("/:imei/settings", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.GetSettings)
			devices.PATCH("/:imei/settings", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.UpdateSettings)
			devices.GET("/:imei/settings/thresholds", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.GetThresholds)
			devices.PATCH("/:imei/settings/thresholds", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.UpdateThresholds)
		}

		// Device tag routes.
		{
			devices.GET("/:imei/tags", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.GetTags)
			devices.PUT("/:imei/tags", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.SetTags)
			devices.POST("/:imei/tags/:tag", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.AddTag)
			devices.DELETE("/:imei/tags/:tag", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.RemoveTag)
		}
	}

	// Confirmation endpoint: a user requests a single-use token to.
	// authorize a risky command before issuing it. Registered independently of.
	// the device-listing rate limiter (which may be unset on the wire path) so it.
	// is available on both server construction paths. Org-scoped + member-checked.
	// like the other tenant routes.
	if s.confirmationHandler != nil {
		confirm := r.Group("/devices")
		confirm.Use(middleware.NewOrganizationContext(nil).Middleware())
		confirm.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		confirm.POST("/:imei/command/confirm", s.confirmationHandler.RequestConfirmation)
	}
}

func (s *Server) setupCommandManagementRoutes(r *gin.RouterGroup) {
	commandMgmt := r.Group("/command")
	// All command routes require organization context for multi-tenant isolation.
	commandMgmt.Use(middleware.NewOrganizationContext(nil).Middleware())
	commandMgmt.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	commandMgmt.Use(middleware.RequestSigningMiddleware(s.signatureVerifier))
	commandMgmt.Use(middleware.MandatoryEncryptionMiddleware(s.encryptKeyFn))
	commandMgmt.GET("/:dispatchId/status", s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.GetStatus)
	// Note: Idempotency is handled globally by tenantGroup middleware.
	commandMgmt.POST("/:dispatchId/retry", s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.Retry)
	commandMgmt.DELETE("/:dispatchId", s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.Cancel)
}

func (s *Server) setupTelemetryRoutes(r *gin.RouterGroup) {
	telemetry := r.Group("/telemetry")
	telemetry.Use(middleware.NewOrganizationContext(nil).Middleware())
	telemetry.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	telemetry.GET("/history", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.Query)
	telemetry.GET("/history/export", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.ExportJSON)
	telemetry.GET("/latest/:deviceId", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.GetLatest)
	telemetry.GET("/stats/:deviceId", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.GetStats)
	telemetry.DELETE("/cleanup", s.requireScope(permission.ActionDevicesTelemetryWrite, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.CleanupOld)
}

func (s *Server) setupConnectionsRoutes(r *gin.RouterGroup) {
	connections := r.Group("/connections")
	connections.Use(middleware.NewOrganizationContext(nil).Middleware())
	connections.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	connections.GET("", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.connectionStatusHandler.GetAllStatus)
	connections.GET("/metrics", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.connectionStatusHandler.GetMetrics)
}

func (s *Server) setupUpdatesRoutes(r *gin.RouterGroup) {
	if s.updatesHandler != nil {
		updatesGroup := r.Group("/updates")
		// All updates routes require organization context for multi-tenant isolation.
		updatesGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
		updatesGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		s.updatesHandler.RegisterRoutes(updatesGroup, s.cookieAuth)
	}
}

func (s *Server) setupDiagnosticsRoutes(r *gin.RouterGroup) {
	if s.diagnosticsInspectHandler != nil || s.diagnosticsTimelineHandler != nil {
		diagnosticsGroup := r.Group("/device")
		diagnosticsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
		diagnosticsGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		diagnosticsGroup.Use(s.requireScope(permission.ActionDevicesDiagnosticsRead, permission.WildcardScope(permission.ScopeDiagnostics)))
		diagnostics.RegisterRoutes(diagnosticsGroup, s.diagnosticsInspectHandler, s.diagnosticsTimelineHandler)
	}
}

func (s *Server) setupSearchRoutes(r *gin.RouterGroup) {
	searchGroup := r.Group("/search")
	searchGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	searchGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		searchGroup.GET("", func(c *gin.Context) {
			orgID := middleware.GetOrganizationID(c)
			q := c.Query("q")
			resultType := c.Query("type")
			limit := 20
			if raw := c.Query("limit"); raw != "" {
				if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 100 {
					limit = parsed
				}
			}
			if s.searchService != nil {
				results, err := s.searchService.Search(c.Request.Context(), q, orgID, resultType, limit, c.Query("tag"), c.Query("sort"), s.searchableTypes(c, orgID))
				if err != nil {
					c.JSON(500, gin.H{"error": "search failed"})
					return
				}
				c.JSON(200, gin.H{"results": results, "query": q})
			} else {
				c.JSON(200, gin.H{"results": []any{}, "query": q})
			}
		})
	}
}

// searchableTypes returns the result types the caller may see. Search itself is
// available to every active member; each resource is included only when the
// caller holds its read action at the resource's own scope.
func (s *Server) searchableTypes(c *gin.Context, orgID string) map[string]bool {
	allowed := map[string]bool{}
	m := middleware.GetMembership(c)
	if m == nil {
		return allowed
	}

	var grants []*permission.ResourcePermission
	if s.grantRepo != nil {
		if user := middleware.GetUserFromContext(c); user != nil {
			grants, _ = s.grantRepo.ListEffective(c.Request.Context(), user.ID, orgID)
		}
	}
	eval := permission.NewEvaluator(string(m.Role), grants)

	allowed["device"] = eval.Grants(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices))
	allowed["member"] = eval.Grants(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg))
	allowed["command"] = eval.Grants(permission.ActionDevicesCommandsRead, permission.WildcardScope(permission.ScopeDevices))
	allowed["event"] = eval.Grants(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices))
	allowed["update"] = eval.Grants(permission.ActionUpdatesRead, permission.WildcardScope(permission.ScopeUpdates))

	return allowed
}

// setupConfigVersionRoutes registers config version history and restore routes.
func (s *Server) setupConfigVersionRoutes(r *gin.RouterGroup) {
	if s.configVersionHandler == nil {
		return
	}
	versionGroup := r.Group("/config-versions")
	versionGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	versionGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		versionGroup.GET("/:resource",
			s.requireScope(permission.ActionProvisioningRead, permission.WildcardScope(permission.ScopeOrg)),
			s.configVersionHandler.List)
		versionGroup.GET("/:resource/:version",
			s.requireScope(permission.ActionProvisioningRead, permission.WildcardScope(permission.ScopeOrg)),
			s.configVersionHandler.Get)
		versionGroup.POST("/:resource/:version/restore",
			s.requireScope(permission.ActionProvisioningWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.configVersionHandler.Restore)
	}
}

// setupAnnotationRoutes registers annotation management routes.
func (s *Server) setupAnnotationRoutes(r *gin.RouterGroup) {
	if s.AnnotationHandler == nil {
		return
	}
	annotationGroup := r.Group("/annotations")
	annotationGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	annotationGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		annotationGroup.GET("",
			s.requireScope(permission.ActionAnnotationsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.List)
		annotationGroup.POST("",
			s.requireScope(permission.ActionAnnotationsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Create)
		annotationGroup.GET("/:id",
			s.requireScope(permission.ActionAnnotationsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Get)
		annotationGroup.PATCH("/:id",
			s.requireScope(permission.ActionAnnotationsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Update)
		annotationGroup.DELETE("/:id",
			s.requireScope(permission.ActionAnnotationsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Delete)
	}
}

// setupServiceAccountRoutes registers service account management routes.
func (s *Server) setupServiceAccountRoutes(r *gin.RouterGroup) {
	if s.ServiceAccountHandler == nil {
		return
	}
	saGroup := r.Group("/service-accounts")
	saGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	saGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		// Registered before "/:id" so "roles" is not captured as an account id.
		// The scope guard is required here too: it is what stashes the caller's
		// evaluator, and the catalog is filtered to what that caller may grant.
		saGroup.GET("/roles",
			s.requireScope(permission.ActionServiceAccountsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.ListFixedRoles)
		saGroup.GET("",
			s.requireScope(permission.ActionServiceAccountsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.List)
		saGroup.POST("",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.Create)
		saGroup.PATCH("/:id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.Update)
		saGroup.DELETE("/:id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.Delete)
		// Token metadata (key prefix, expiry, last use) is management data, not
		// account data: reading the account must not expose the fingerprints of
		// its credentials, so listing tokens needs the write grant.
		saGroup.GET("/:id/tokens",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.ListTokens)
		saGroup.POST("/:id/tokens",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.CreateToken)
		saGroup.DELETE("/:id/tokens/:token_id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.RevokeToken)
		saGroup.PATCH("/:id/tokens/:token_id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.UpdateTokenRoles)
		saGroup.POST("/:id/tokens/:token_id/rotate",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.RotateToken)
	}
}

// setupNotificationRoutes registers contact point management routes.
func (s *Server) setupNotificationRoutes(r *gin.RouterGroup) {
	if s.ContactPointHandler == nil {
		return
	}
	notificationGroup := r.Group("/notifications")
	notificationGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	notificationGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		notificationGroup.GET("/contact-points",
			s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.ContactPointHandler.List)
		notificationGroup.POST("/contact-points",
			s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ContactPointHandler.Create)
		notificationGroup.GET("/contact-points/:id",
			s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.ContactPointHandler.Get)
		notificationGroup.PATCH("/contact-points/:id",
			s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ContactPointHandler.Update)
		notificationGroup.DELETE("/contact-points/:id",
			s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ContactPointHandler.Delete)
		notificationGroup.POST("/contact-points/:id/test",
			s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ContactPointHandler.Test)
		notificationGroup.GET("/contact-points/:id/deliveries",
			s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.ContactPointHandler.Deliveries)
	}
}

// setupAlertRoutes registers org-scoped alert rule management routes.
func (s *Server) setupAlertRoutes(r *gin.RouterGroup) {
	if s.alertHandler == nil {
		return
	}
	alertsGroup := r.Group("/alerts")
	alertsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	alertsGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		alertsGroup.GET("/rules",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.List)
		alertsGroup.POST("/rules",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Create)
		alertsGroup.GET("/rules/:id",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Get)
		alertsGroup.PATCH("/rules/:id",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Update)
		alertsGroup.DELETE("/rules/:id",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Delete)
		alertsGroup.POST("/rules/:id/evaluate",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Evaluate)
		alertsGroup.GET("/history",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.History)
		alertsGroup.GET("/rules/:id/history",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.History)
	}
}

func (s *Server) setupAccountRoutes(r *gin.RouterGroup) {
	if s.authHandlers == nil || s.authHandlers.Me == nil {
		return
	}

	account := r.Group("/auth")
	account.Use(middleware.NoCache())
	account.Use(s.mwFactory.CSRF())
	{
		account.GET("/me", s.authHandlers.Me.Handle)
		account.PATCH("/me", s.authHandlers.Settings.UpdateName)
		account.GET("/me/profile-summary", s.authHandlers.Profile.Summary)
		account.POST("/me/avatar", s.authHandlers.Profile.UploadAvatar)
		account.GET("/me/settings", s.authHandlers.Settings.GetSettings)
		account.PATCH("/me/settings", s.authHandlers.Settings.UpdateSettings)
		account.GET("/me/thresholds", s.authHandlers.Settings.GetThresholds)
		account.PATCH("/me/thresholds", s.authHandlers.Settings.UpdateThresholds)
		account.GET("/me/notifications", s.authHandlers.Settings.GetNotifications)
		account.PATCH("/me/notifications", s.authHandlers.Settings.UpdateNotifications)
		account.POST("/me/notifications/webhook/test", s.authHandlers.Settings.TestWebhook)
		account.POST("/me/notifications/webhook/rotate", s.authHandlers.Settings.RotateWebhookSecret)
		account.GET("/me/notifications/history", s.authHandlers.NotificationHistory.List)
		account.GET("/me/notifications/devices", s.authHandlers.NotificationHistory.ListDeviceEvents)
		account.POST("/me/notifications/history/read", s.authHandlers.NotificationHistory.MarkRead)
		account.GET("/me/notifications/push/public-key", s.authHandlers.Push.PublicKey)
		account.POST("/me/notifications/push/subscribe", s.authHandlers.Push.Subscribe)
		account.POST("/me/notifications/push/test", s.authHandlers.Push.Test)
		account.POST("/me/notifications/push/unsubscribe", s.authHandlers.Push.Unsubscribe)
	}
}

func (s *Server) setupAPIKeysRoutes(r *gin.RouterGroup) {
	if s.apiKeysHandler != nil {
		authGroup := r.Group("/auth")
		authGroup.Use(middleware.NoCache())
		authGroup.Use(s.mwFactory.CSRF())
		s.apiKeysHandler.RegisterRoutes(authGroup)
	}
}

// setupSessionsRoutes configures session management routes under /v1/auth/sessions.
// These routes require authentication (session cookie) but NOT organization context.
func (s *Server) setupSessionsRoutes(r *gin.RouterGroup) {
	sessionsGroup := r.Group("/auth/sessions")
	// Note: Auth middleware is applied at the tenantGroup level, not here.
	// Sessions are per-user, not per-organization.
	sessionsGroup.Use(middleware.NoCache())
	{
		sessionsGroup.GET("", s.authHandlers.Sessions.ListSessions)
		sessionsGroup.GET("/concurrent", s.authHandlers.Sessions.CheckConcurrent)
		sessionsGroup.DELETE("/:id", s.authHandlers.Sessions.RevokeSession)
		sessionsGroup.DELETE("", s.authHandlers.Sessions.RevokeAllExceptCurrent)
		sessionsGroup.POST("/revoke-all", s.authHandlers.Sessions.RevokeAllDevices)
		sessionsGroup.GET("/:id", s.authHandlers.Sessions.GetSession)
	}
}

// setupClientCredentialsRoutes configures client credentials (API key) routes under /v1/auth/client-credentials.
// These routes require both authentication AND organization context for org-scoped API key management.
func (s *Server) setupClientCredentialsRoutes(r *gin.RouterGroup) {
	clientCredsGroup := r.Group("/auth/client-credentials")
	clientCredsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	clientCredsGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	clientCredsGroup.Use(s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)))
	clientCredsGroup.Use(middleware.NoCache())
	{
		clientCredsGroup.POST("", s.authHandlers.ClientCreds.Create)
		clientCredsGroup.GET("", s.authHandlers.ClientCreds.List)
		clientCredsGroup.GET("/:clientId", s.authHandlers.ClientCreds.Get)
		clientCredsGroup.DELETE("/:clientId", s.authHandlers.ClientCreds.Delete)
		clientCredsGroup.PATCH("/:clientId", s.authHandlers.ClientCreds.Update)
		clientCredsGroup.POST("/:clientId/rotate-secret", s.authHandlers.ClientCreds.RotateSecret)
	}
}

func (s *Server) setupOrganizationRoutes(r *gin.RouterGroup) {
	if s.organizationHandler == nil {
		return
	}

	// Organization routes.
	//
	// POST "" and GET "" are instance-scoped: a caller with no membership must
	// still be able to create their first organisation and list what they belong
	// to. Gating them on an org role was the bootstrap hole — creating the first
	// org required settings.write on org:*, which is impossible before a
	// membership exists. The remaining routes are org-scoped.
	orgs := r.Group("/organizations")
	orgs.Use(s.cookieAuth.Middleware())
	{
		orgs.POST("", s.requireInstanceScope(permission.ActionOrgCreate), s.organizationHandler.Create)
		orgs.GET("", s.requireInstanceScope(permission.ActionOrgList), s.organizationHandler.List)
	}

	orgScoped := orgs.Group("")
	orgScoped.Use(middleware.NewOrganizationContext(nil).Middleware())
	orgScoped.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		orgScoped.GET("/:id", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Get)
		orgScoped.PATCH("/:id", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Update)
		orgScoped.DELETE("/:id", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Delete)
		// Pause and resume. Both are settings.write to reach the handler; the handler
		// enforces super_admin, which is the authority that matches deleting the
		// organisation. They are also the only org-scoped writes a paused
		// organisation still accepts (see the pause gate in the membership middleware).
		orgScoped.POST("/:id/pause", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Pause)
		orgScoped.POST("/:id/resume", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Resume)

		// Member routes: member management (suspend/reinstate/remove/role) requires members:write.
		orgScoped.GET("/:id/members", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.List)
		orgScoped.DELETE("/:id/members/:memberId", s.requireScope(permission.ActionMembersDelete, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.Remove)
		orgScoped.PATCH("/:id/members/:memberId", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.UpdateRole)
		orgScoped.POST("/:id/members/:memberId/transfer", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.TransferOwnership)
		orgScoped.POST("/:id/members/:memberId/suspend", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.Suspend)
		orgScoped.POST("/:id/members/:memberId/reinstate", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.Reinstate)

		// Time-boxed permissions: a higher-role member lends one action on one scope to
		// a lower-role member until a deadline. Reading them is members.read; granting
		// and revoking are members.write, and the service additionally requires a
		// strictly higher role and that the actor already holds the action.
		if s.elevationHandler != nil {
			orgScoped.GET("/:id/elevations", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.List)
			orgScoped.GET("/:id/grantable", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.Grantable)
			orgScoped.POST("/:id/elevations", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.Grant)
			orgScoped.DELETE("/:id/elevations/:elevationId", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.Revoke)
		}

		// Invitation routes under organizations.
		orgScoped.GET("/:id/invitations", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.invitationHandler.ListByOrganization)

		orgScoped.GET("/:id/permissions/catalog", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.permissionCatalogHandler)
		orgScoped.GET("/:id/audit", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.accessAuditHandler)
		orgScoped.GET("/:id/audit/export", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.accessAuditExportHandler)

		// Organization settings routes.
		if s.organizationSettingsHandler != nil {
			orgScoped.GET("/:id/settings", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.GetSettings)
			// The inheritable preference defaults, readable by any member (settings.read is
			// granted to viewer and up) so a non-admin can inherit them. The full settings
			// above stay admin-only. The write reaches every member, so it is settings.write.
			orgScoped.GET("/:id/preferences", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.GetPreferences)
			orgScoped.PATCH("/:id/preferences", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.UpdatePreferences)
			// Organisation policy: binding settings no member can inherit or override.
			// Read is settings.read so a member can see the rules that apply to them;
			// write is settings.write because it reaches every member.
			if s.organizationPolicyHandler != nil {
				orgScoped.GET("/:id/policy", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationPolicyHandler.GetPolicy)
				orgScoped.PATCH("/:id/policy", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationPolicyHandler.UpdatePolicy)
			}
			orgScoped.PATCH("/:id/settings", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.UpdateSettings)
			orgScoped.GET("/:id/settings/thresholds", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.GetThresholds)
			orgScoped.PATCH("/:id/settings/thresholds", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.UpdateThresholds)
		}

		// Device transfer route (super_admin source + target membership enforced in handler).
		if s.transferHandler != nil {
			orgScoped.POST("/:id/devices/:imei/transfer", s.requireScope(permission.ActionDevicesAssignmentWrite, permission.WildcardScope(permission.ScopeDevices)), s.transferHandler.Transfer)
		}
	}

	// Invitation routes (public + authenticated).
	//
	// Creating an invitation adds a member to an organisation, so it is an
	// org-scoped write: the org is resolved from the credential and the caller
	// must hold members.write, exactly like the sibling member routes. Without
	// this guard the only check was the service role test, invisible to the
	// route audit.
	invitations := r.Group("/invitations")
	invitations.Use(s.cookieAuth.Middleware())
	invitations.Use(middleware.NewOrganizationContext(nil).Middleware())
	invitations.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		// Note: Idempotency is handled globally by tenantGroup middleware.
		invitations.POST("", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.invitationHandler.Create)
		invitations.GET("", s.invitationHandler.ListByInviter)
		invitations.DELETE("/:id", s.invitationHandler.Delete)
	}

	// Public invitation acceptance routes.
	invite := r.Group("/invite")
	{
		invite.GET("/:token", s.invitationHandler.GetByToken)
		// Note: Idempotency is handled globally by tenantGroup middleware.
		invite.POST("/:token/accept", s.invitationHandler.Accept)
		invite.POST("/:token/reject", s.invitationHandler.Reject)
	}

	// My invitations (pending for current user).
	me := r.Group("/me")
	me.Use(s.cookieAuth.Middleware())
	{
		me.GET("/invitations", s.invitationHandler.ListPendingForEmail)
		// Effective capabilities across the three grant stores. Org context is
		// resolved for this route only, and is optional: a caller with no
		// membership still gets personal and instance, which is what the
		// first-org bootstrap needs.
		me.GET("/capabilities",
			middleware.NewOrganizationContext(skipIfMissing).Middleware(),
			s.capabilitiesHandler)
		me.GET("/thresholds", s.authHandlers.Settings.GetThresholds)
		me.PATCH("/thresholds", s.authHandlers.Settings.UpdateThresholds)
		me.GET("/notifications", s.authHandlers.Settings.GetNotifications)
		me.PATCH("/notifications", s.authHandlers.Settings.UpdateNotifications)
		me.POST("/notifications/webhook/test", s.authHandlers.Settings.TestWebhook)
		me.POST("/notifications/webhook/rotate", s.authHandlers.Settings.RotateWebhookSecret)
	}

	// User settings routes (under /v1/me/settings for simpler UX).
	meSettings := r.Group("/me/settings")
	meSettings.Use(s.cookieAuth.Middleware())
	meSettings.Use(middleware.NoCache())
	{
		meSettings.GET("", s.authHandlers.Settings.GetSettings)
		meSettings.PATCH("", s.authHandlers.Settings.UpdateSettings)
	}

	mePrefs := r.Group("/me/preferences")
	mePrefs.Use(s.cookieAuth.Middleware())
	// Resolve the organisation so the theme cascade (user > org > default) can
	// read the org tier. skipIfMissing: a user with no organisation selected has
	// no org tier, which is valid for this endpoint.
	skipOrgIfMissing := true
	mePrefs.Use(middleware.NewOrganizationContext(&skipOrgIfMissing).Middleware())
	mePrefs.Use(middleware.NoCache())
	{
		mePrefs.GET("", s.authHandlers.Settings.GetPreferences)
		mePrefs.PATCH("", s.authHandlers.Settings.UpdatePreferences)
	}
}

func (s *Server) setupMethodHandlers() {
	s.engine.NoMethod(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/v1/") || strings.HasPrefix(c.Request.URL.Path, "/api/") {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "the requested method is not allowed for this endpoint"))

			return
		}
		s.dashboardHandler(c)
	})
	s.engine.NoRoute(func(c *gin.Context) {
		s.dashboardHandler(c)
	})
}
