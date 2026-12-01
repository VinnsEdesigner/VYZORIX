// Package wire provides dependency injection utilities for the API server.
//
// This package centralizes all dependency wiring to keep server.go minimal.
// Use WireServer() to create a fully configured Server instance.
package wire

import (
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/client"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/command"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/confirmation"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/keys"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	updatesapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/updates"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	domaincommand "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/appcheck"
	infraConfig "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	cryptohmac "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/crypto"
	emailService "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/email"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/fcm"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/metrics"
	infranotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/notification"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/worker"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"

	"github.com/gin-gonic/gin"
	"log/slog"
)

// ServerDependencies contains all dependencies needed to create a Server.
type ServerDependencies struct {
	UserRepo              user.Repository
	FCMNotifier           fcm.Notifier
	FCMRetryWorker        *worker.FCMRetryWorker
	Hub                   *hub.Hub
	DB                    *storage.SQLite
	DeviceRepo            *storage.DeviceRepository
	DeviceDeletionWorker  *worker.DeviceDeletionWorker
	EmailService          *emailService.Service
	EmailVerificationRepo *storage.EmailVerificationRepository
	CommandService        *command.Service
	AuthService           *auth.AuthService
	AuthLimiter           *middleware.RateLimiter
	IPIntelligence        *middleware.IPIntelligence
	Log                   *slog.Logger
	SessionManager        *infraauth.SessionManager
	GoogleVerifier        *infraauth.GoogleTokenVerifier
	RateLimiter           *middleware.RateLimiter
	CommandOutbox         *command.Outbox
	AppCheckVerifier      *appcheck.Verifier
	DeviceService         *device.Service
	Lockout               *middleware.Lockout
	ClientService         *client.Service
	Metrics               *metrics.Metrics
	AuditLogger           *audit.Logger
	NotificationAudit     *infranotification.Repository
	PushRepo              *storage.PushSubscriptionRepository
	NotificationService   *notification.Service
	TelemetryRepo         *storage.TelemetryRepository
	UpdatesStorage        *storage.UpdatesStorage
	UpdatesService        *updatesapp.Service
	APIKeyService         *keys.APIKeyService
	DeviceSettingsService *device.DeviceSettingsService
	OrgService            *orgapplication.OrganizationService
	MemberService         *orgapplication.MemberService
	InvitationService     *orgapplication.InvitationService
	InvitationStorage     *storage.InvitationStorage
	OrgSettingsService    *orgapplication.OrganizationSettingsService
	PolicyService         *orgapplication.PolicyService
	IdempotencyRepo       *storage.IdempotencyRepository
	ConfirmationService   *confirmation.Service
	Config                infraConfig.Config
}

// ServerResult contains the fully wired server components.
type ServerResult struct {
	Engine              *gin.Engine
	MiddlewareSet       *MiddlewareSet
	HandlerSet          *HandlerSet
	Presenter           *response.Presenter
	HmacVerifier        *cryptohmac.Verifier
	SessionSignVerifier *cryptohmac.Verifier
	EncryptKeyFn        func(clientID string) ([]byte, bool)
	CookieAuth          *middleware.CookieAuth
	SignatureVerifier   *middleware.SignatureVerifier
	Lockout             *middleware.Lockout
	CSRFProtector       *middleware.CSRFProtector
	TurnstileVerifier   *middleware.TurnstileVerifier
	RevocationList      *infraauth.RevocationList
	IPIntelligence      *middleware.IPIntelligence
	SessionManager      *infraauth.SessionManager
}

// Server combines ServerDependencies and ServerResult for wire-compatible return.
type Server struct {
	Dependencies *ServerDependencies
	Result       *ServerResult
}

// WireServer wires all server dependencies.
func WireServer(deps ServerDependencies) *ServerResult {
	result := &ServerResult{}

	// Wire middleware first.
	mwCfg := MiddlewareConfig{
		Log:            deps.Log,
		SessionManager: deps.SessionManager,
		AuthService:    deps.AuthService,
		ClientService:  deps.ClientService,
		APIKeyService:  deps.APIKeyService,
		// AuditLogger is required by the API-key middleware's wiring guard: without it
		// TenantAPIKeyAuth is never created here, and the server's backfill builds one with
		// no user lookup — which is how an API key ended up carrying an empty instance role.
		AuditLogger: deps.AuditLogger,
		// Passed so the API-key middleware can load the caller's real account. Without it a
		// guard reads an empty InstanceRole and an API key can never reach an instance route.
		UserRepo:           deps.UserRepo,
		AllowedOrigins:     deps.Config.AllowedOrigins,
		EnforceHMAC:        deps.Config.EnforceHMAC,
		HMACWindow:         deps.Config.HMACWindow,
		PublicDir:          deps.Config.PublicDir,
		JWTSecret:          deps.Config.JWTSecret,
		RateLimitPerMin:    deps.Config.RateLimitPerMin,
		AuthRateLimitMin:   deps.Config.AuthRateLimitMin,
		TenantRateLimitMin: deps.Config.TenantRateLimitMin,
	}
	result.MiddlewareSet = WireMiddleware(mwCfg)

	// Get middleware instances.
	result.HmacVerifier = result.MiddlewareSet.HmacVerifier
	result.SessionSignVerifier = result.MiddlewareSet.SessionSignVerifier
	result.EncryptKeyFn = result.MiddlewareSet.EncryptKeyFn
	result.CookieAuth = result.MiddlewareSet.CookieAuth
	result.SignatureVerifier = result.MiddlewareSet.SignatureVerifier
	result.Lockout = result.MiddlewareSet.Lockout
	result.CSRFProtector = result.MiddlewareSet.CSRFProtector
	result.TurnstileVerifier = result.MiddlewareSet.TurnstileVerifier
	result.RevocationList = result.MiddlewareSet.RevocationList
	result.IPIntelligence = result.MiddlewareSet.IPIntelligence
	result.SessionManager = deps.SessionManager

	// Create presenter.
	result.Presenter = response.NewPresenter(deps.AuthService, deps.AuditLogger, deps.IPIntelligence)

	if deps.MemberService != nil {
		deps.MemberService.SetAuditLogger(deps.AuditLogger)
	}
	if deps.InvitationService != nil {
		deps.InvitationService.SetAuditLogger(deps.AuditLogger)
	}

	// Wire handlers.
	handlerDeps := HandlerDependencies{
		AuthService:           deps.AuthService,
		SessionManager:        deps.SessionManager,
		Config:                deps.Config,
		GoogleVerifier:        deps.GoogleVerifier,
		ClientService:         deps.ClientService,
		EmailService:          deps.EmailService,
		EmailVerificationRepo: deps.EmailVerificationRepo,
		Lockout:               deps.Lockout,
		UserRepo:              deps.UserRepo,
		AuditLogger:           deps.AuditLogger,
		IPIntelligence:        deps.IPIntelligence,
		Presenter:             result.Presenter,
		DeviceService:         deps.DeviceService,
		Hub:                   deps.Hub,
		CommandService:        deps.CommandService,
		RiskEvaluator:         domaincommand.NewRiskEvaluator(),
		FCMNotifier:           deps.FCMNotifier,
		AppCheckVerifier:      deps.AppCheckVerifier,
		Log:                   deps.Log,
		HmacVerifier:          result.HmacVerifier,
		DB:                    deps.DB,
		UpdatesStorage:        deps.UpdatesStorage,
		OrgService:            deps.OrgService,
		MemberService:         deps.MemberService,
		InvitationService:     deps.InvitationService,
		OrgSettingsService:    deps.OrgSettingsService,
		PolicyService:         deps.PolicyService,
		DeviceSettingsService: deps.DeviceSettingsService,
		DeviceRepo:            deps.DeviceRepo,
		ConfirmationService:   deps.ConfirmationService,
		NotificationAudit:     deps.NotificationAudit,
		PushRepo:              deps.PushRepo,
		NotificationService:   deps.NotificationService,
		// Built here rather than through the provider set: it depends only on
		// config, and threading it through the wire graph would add a node for a
		// value constructed once. Nil when no key is configured, which the
		// consumers treat as "use the legacy HMAC path".
		ServerSigner: ProvideServerSigner(deps.Config, deps.Log),
	}
	result.HandlerSet = WireHandlers(handlerDeps)

	// Create Gin engine.
	if deps.Config.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	result.Engine = gin.New()
	result.Engine.Use(middleware.GinPanicRecovery(deps.Log))

	return result
}
