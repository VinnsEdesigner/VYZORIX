// Package audit provides audit logging functionality for security events.
package audit

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/redaction"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

// AuditLogger defines the interface for audit logging operations.
type AuditLogger interface {
	APIKeyCreated(ctx context.Context, userID, keyID, keyName, keyPrefix, scope, ipAddress, userAgent string)
	APIKeyUpdated(ctx context.Context, userID, keyID, keyName, changes, ipAddress, userAgent string)
	APIKeyRevoked(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string)
	APIKeyDeleted(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string)
	APIKeyRotated(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string)
	APIKeyFailed(ctx context.Context, userID, keyPrefix, ipAddress, userAgent, reason string)
}

const (
	// auditLogBufferSize is the size of the audit event channel buffer.
	// Events beyond this buffer will block until the writer processes them.
	auditLogBufferSize = 10000
)

// Logger handles logging of security events to the audit repository.

// fire-and-forget goroutines per event, ensuring events are not dropped on shutdown.

// ActorLookup resolves a user's address for the audit trail. It is an interface so the
// audit package does not depend on the user repository.
type ActorLookup interface {
	EmailForUser(ctx context.Context, userID string) (string, error)
}

type Logger struct {
	separateRepo interface {
		Log(context.Context, *Entry) error
	}
	repo *Repository
	log  *slog.Logger
	// actorLookup names the person behind an admin action. Optional: without it an entry
	// still carries the user id.
	actorLookup ActorLookup
	done        chan struct{}
	events      chan *Entry
	wg          sync.WaitGroup
}

// Compile-time check that Logger implements AuditLogger.
var _ AuditLogger = (*Logger)(nil)

// NoOpLogger is a no-operation audit logger for testing and environments.
// without an audit store. It satisfies AuditLogger and the command-handler's.
// auditLogger interface with zero-cost no-op methods.
type NoOpLogger struct{}

// NewNoOpLogger returns a ready-to-use NoOpLogger.
func NewNoOpLogger() *NoOpLogger { return &NoOpLogger{} }

func (n *NoOpLogger) APIKeyCreated(ctx context.Context, userID, keyID, keyName, keyPrefix, scope, ipAddress, userAgent string) {
}
func (n *NoOpLogger) APIKeyUpdated(ctx context.Context, userID, keyID, keyName, changes, ipAddress, userAgent string) {
}
func (n *NoOpLogger) APIKeyRevoked(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string) {
}
func (n *NoOpLogger) APIKeyDeleted(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string) {
}
func (n *NoOpLogger) APIKeyRotated(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string) {
}
func (n *NoOpLogger) APIKeyFailed(ctx context.Context, userID, keyPrefix, ipAddress, userAgent, reason string) {
}

// CommandExecuted is a no-op for the command execution audit event.
func (n *NoOpLogger) CommandExecuted(ctx context.Context, e CommandExecutedEvent) {}

// PTYSession is a no-op for the terminal session audit event.
func (n *NoOpLogger) PTYSession(_ context.Context, _ PTYSessionEvent) {}

// Deploy is a no-op for the deploy audit event.
func (n *NoOpLogger) Deploy(_ context.Context, _ DeployEvent) {}

// NoOpAuditRepo is a no-operation audit repository for when no separate DB is configured.
type NoOpAuditRepo struct{}

func (n *NoOpAuditRepo) Log(ctx context.Context, entry *Entry) error { return nil }

// Compile-time check that NoOpAuditRepo implements the interface.
var _ interface {
	Log(context.Context, *Entry) error
} = (*NoOpAuditRepo)(nil)

// LoggerConfig holds configuration for the audit logger.
type LoggerConfig struct {
	SeparateDBPath string
	RetentionDays  int
	Enabled        bool
	SeparateDB     bool
}

// DefaultLoggerConfig returns the default audit logger configuration.
func DefaultLoggerConfig() LoggerConfig {
	return LoggerConfig{
		Enabled:       true,
		RetentionDays: 90,
		SeparateDB:    false, // Default to co-located for backward compatibility.
	}
}

// NewLogger creates a new audit logger with a single writer goroutine.

func NewLogger(repo *Repository, log *slog.Logger, cfg LoggerConfig, separateRepo interface {
	Log(context.Context, *Entry) error
}) *Logger {
	l := &Logger{
		repo:         repo,
		log:          log,
		done:         make(chan struct{}),
		events:       make(chan *Entry, auditLogBufferSize),
		separateRepo: separateRepo,
	}

	// Start single writer goroutine that drains the channel.
	l.wg.Add(1)
	go l.writer()

	return l
}

// SetActorLookup wires the resolver used to name the person behind an admin action.
// Called once at startup, before the server serves; without it an entry still carries the
// user id, so this is enrichment rather than a requirement.
func (l *Logger) SetActorLookup(lookup ActorLookup) { l.actorLookup = lookup }

// writer is the single goroutine that processes audit events from the channel.
// and writes them to the repository.
func (l *Logger) writer() {
	defer l.wg.Done()

	for {
		select {
		case entry := <-l.events:
			if entry == nil {
				// Channel closed, flush remaining events.
				for entry := range l.events {
					l.writeEntry(entry)
				}
				return
			}
			l.writeEntry(entry)
		case <-l.done:
			// Shutdown requested, flush remaining events.
			close(l.events)
			for entry := range l.events {
				l.writeEntry(entry)
			}
			return
		}
	}
}

// writeEntry writes one entry to every configured store.
//
// The entry is sanitized first. Audit metadata is free-form: a caller recording why an
// action failed can pass a driver error carrying a connection string, and the audit
// table is read back through an API. Redacting at this single funnel means every caller
// is covered without each one remembering.
func (l *Logger) writeEntry(entry *Entry) {
	entry = sanitizeEntry(entry)

	// Write to primary repository.
	if err := l.repo.Log(context.Background(), entry); err != nil {
		l.log.Error("failed to write audit log",
			slog.String("action", string(entry.Action)),
			slog.String("error", err.Error()))
	}

	if l.separateRepo != nil {
		if err := l.separateRepo.Log(context.Background(), entry); err != nil {
			l.log.Error("failed to write audit log to separate DB",
				slog.String("action", string(entry.Action)),
				slog.String("error", err.Error()))
		}
	}
}

// sanitizeEntry returns a copy of the entry with its free-text fields redacted.
//
// A copy rather than a mutation: the caller may still hold the entry, and silently
// rewriting its fields would surprise them.
func sanitizeEntry(entry *Entry) *Entry {
	if entry == nil {
		return nil
	}

	out := *entry
	r := redaction.DefaultRedactor

	if IsAccessAction(string(entry.Action)) {
		// Access metadata is structured identity (target_email/role/status), what an
		// access review reads; keep it verbatim. Other audit metadata is free text.
		out.Metadata = entry.Metadata
	} else {
		out.Metadata = r.RedactMapKey(entry.Metadata)
	}
	out.OldValue = r.Redact(entry.OldValue)
	out.NewValue = r.Redact(entry.NewValue)
	out.UserAgent = r.Redact(entry.UserAgent)

	return &out
}

// LogEvent logs a security event to the audit repository via buffered channel.

// writer goroutine, ensuring proper shutdown drainage.
// CountForUser returns how many audit entries the user has, i.e. how many
// audited actions they have taken. A read-only convenience over the repository
// so a profile summary can show an activity count without the caller reaching
// for the repository directly. A nil repo (no audit store configured) counts 0.
func (l *Logger) CountForUser(ctx context.Context, userID string) (int, error) {
	if l.repo == nil {
		return 0, nil
	}

	return l.repo.Count(ctx, Query{UserID: userID})
}

// List returns audit entries from the primary store.
func (l *Logger) List(ctx context.Context, q Query) ([]Entry, error) {
	if l == nil || l.repo == nil {
		return nil, nil
	}

	return l.repo.List(ctx, q)
}

// Count returns the number of audit entries matching the query in the primary
// store.
func (l *Logger) Count(ctx context.Context, q Query) (int, error) {
	if l == nil || l.repo == nil {
		return 0, nil
	}

	return l.repo.Count(ctx, q)
}

// orgContextKey carries the request's organisation into the audit write, so a caller that
// already has the org context in hand does not have to thread it through every helper.
type orgContextKey struct{}

// actorContextKey carries the acting user into the audit write. Services audit with the
// request context, which has no gin context to read an actor from, so the actor has to
// travel the same way the organisation does.
type actorContextKey struct{}

// WithActor returns a context that attributes audit entries written through it to userID.
func WithActor(ctx context.Context, userID string) context.Context {
	if userID == "" {
		return ctx
	}

	return context.WithValue(ctx, actorContextKey{}, userID)
}

// WithOrg returns a context that attributes audit entries written through it to orgID.
//
// It is the single place org attribution is set. Callers keep passing the request context;
// only the presenter needs to decorate it once, which is why no audit call site can forget
// the org and silently write an unattributable row.
func WithOrg(ctx context.Context, orgID string) context.Context {
	if orgID == "" {
		return ctx
	}

	return context.WithValue(ctx, orgContextKey{}, orgID)
}

// OrgFromContext returns the organisation carried by the request context, or "".
func OrgFromContext(ctx context.Context) string {
if orgID, ok := ctx.Value(orgContextKey{}).(string); ok {
return orgID
}
return ""
}

// Record writes an audit entry for a resource mutation. The actor and organisation
// come from the context (see WithActor and WithOrg), so a handler only has to say
// what happened; nil-safe, so a handler wired without an audit logger still works.
func (l *Logger) Record(ctx context.Context, action Action, resourceType, resourceID, message string, metadata map[string]string) {
	if l == nil {
		return
	}

	l.LogEvent(ctx, &Entry{
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Message:      message,
		Metadata:     metadata,
		Result:       ResultSuccess,
	})
}

func (l *Logger) LogEvent(ctx context.Context, entry *Entry) {
	if entry.OrgID == "" {
		if orgID, ok := ctx.Value(orgContextKey{}).(string); ok {
			entry.OrgID = orgID
		}
	}

	if entry.UserID == "" {
		if actorID, ok := ctx.Value(actorContextKey{}).(string); ok {
			entry.UserID = actorID
			if entry.ActorType == "" {
				entry.ActorType = "user"
			}
		}
	}

	if entry.ID == "" {
		entry.ID = uuid.New()
	}

	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}

	// Every entry carries a sentence, so no row ever reads as a bare identifier. A writer
	// that composed its own message keeps it; the rest get one derived from the action and
	// the fields they already set. This is the one place that guarantee is made, so a new
	// writer cannot forget it.
	if entry.Message == "" {
		entry.Message = composeMessage(entry)
	}

	select {
	case l.events <- entry:
		// Event queued successfully.
	case <-l.done:
		// Logger is shutting down, log directly (may block briefly).
		l.writeEntry(entry)
	default:
		// Buffer full - log and warn that buffer is saturated.
		l.log.Warn("audit log buffer full, logging synchronously",
			slog.String("action", string(entry.Action)))
		l.writeEntry(entry)
	}
}

// Shutdown gracefully shuts down the audit logger, ensuring all pending events.
// are written before returning. Call this during application shutdown.

func (l *Logger) Shutdown(ctx context.Context) error {
	close(l.done)

	done := make(chan struct{})
	go func() {
		l.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// LoginSuccess logs a successful login event.
//
// actorEmail is recorded so the activity log can name the person. Without it the reader has
// only the opaque user id and falls back to showing it.
func (l *Logger) LoginSuccess(ctx context.Context, userID, actorEmail, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:     userID,
		ActorEmail: actorEmail,
		ActorType:  ActorTypeUser,
		Action:     ActionLoginSuccess,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		Result:     ResultSuccess,
	})
}

// LoginFailed logs a failed login attempt.
//
// userID may be empty when the address belongs to nobody; the attempted address is kept in
// metadata rather than in the user id column, which holds a real user id or nothing.
func (l *Logger) LoginFailed(ctx context.Context, userID, attemptedEmail, ipAddress, userAgent, reason string) {
	metadata := map[string]string{"reason": reason}
	if attemptedEmail != "" {
		metadata["attempted_email"] = attemptedEmail
	}

	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionLoginFailed,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultFailure,
		Metadata:  metadata,
	})
}

// Logout logs a logout event.
func (l *Logger) Logout(ctx context.Context, userID, actorEmail, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:     userID,
		ActorEmail: actorEmail,
		ActorType:  ActorTypeUser,
		Action:     ActionLogout,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		Result:     ResultSuccess,
	})
}

// Register logs a registration event.
func (l *Logger) Register(ctx context.Context, userID, actorEmail, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:     userID,
		ActorEmail: actorEmail,
		ActorType:  ActorTypeUser,
		Action:     ActionRegister,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		Result:     ResultSuccess,
	})
}

// PasswordChange logs a password change event.
func (l *Logger) PasswordChange(ctx context.Context, userID, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionPasswordChange,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultSuccess,
	})
}

// AccountLocked logs an account lockout event.
func (l *Logger) AccountLocked(ctx context.Context, userID, ipAddress string, attempts int) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionAccountLocked,
		IPAddress: ipAddress,
		Result:    ResultBlocked,
		Metadata:  map[string]string{"attempts": fmt.Sprintf("%d", attempts)},
	})
}

// SessionRevoked logs a session revocation event.
func (l *Logger) SessionRevoked(ctx context.Context, userID, ipAddress, userAgent, reason string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionSessionRevoked,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultSuccess,
		Metadata:  map[string]string{"reason": reason},
	})
}

// CSRFFailure logs a CSRF validation failure.
func (l *Logger) CSRFFailure(ctx context.Context, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		Action:    ActionCSRFFailure,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultBlocked,
	})
}

// SigningFailure logs a request signing validation failure.
func (l *Logger) SigningFailure(ctx context.Context, ipAddress, userAgent, reason string) {
	l.LogEvent(ctx, &Entry{
		Action:    ActionSigningFailure,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultBlocked,
		Metadata:  map[string]string{"reason": reason},
	})
}

// RateLimitExceeded logs a rate limit exceeded event.
func (l *Logger) RateLimitExceeded(ctx context.Context, ipAddress, userAgent, endpoint string) {
	l.LogEvent(ctx, &Entry{
		Action:       ActionRateLimitExceeded,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		ResourceType: "endpoint",
		ResourceID:   endpoint,
		Result:       ResultBlocked,
	})
}

// APIClientCreated logs an API client creation event.
func (l *Logger) APIClientCreated(ctx context.Context, userID, clientID, ipAddress string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIClientCreated,
		ResourceType: "api_client",
		ResourceID:   clientID,
		IPAddress:    ipAddress,
		Result:       ResultSuccess,
	})
}

// APIClientRevoked logs an API client revocation event.
func (l *Logger) APIClientRevoked(ctx context.Context, userID, clientID, ipAddress string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIClientRevoked,
		ResourceType: "api_client",
		ResourceID:   clientID,
		IPAddress:    ipAddress,
		Result:       ResultSuccess,
	})
}

// APIClientSecretRotated logs an API client secret rotation event.
func (l *Logger) APIClientSecretRotated(ctx context.Context, userID, clientID, ipAddress string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIClientSecretRotated,
		ResourceType: "api_client",
		ResourceID:   clientID,
		IPAddress:    ipAddress,
		Result:       ResultSuccess,
	})
}

// SigningKeyRotated logs a signing key rotation event.
func (l *Logger) SigningKeyRotated(ctx context.Context, userID, clientID, ipAddress string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionSigningKeyRotated,
		ResourceType: "signing_key",
		ResourceID:   clientID,
		IPAddress:    ipAddress,
		Result:       ResultSuccess,
	})
}

// AdminAction logs an admin action event.
//
// The `action` argument is the specific thing that happened ("delete_user"), and it used to
// be discarded: every one of these wrote the same opaque "admin_action" with no detail, so a
// reader could see that an admin did *something* and nothing more. It is now kept in
// metadata and turned into a sentence, which is what a person reading the log needs.
func (l *Logger) AdminAction(ctx context.Context, userID, action, resourceType, resourceID, ipAddress string, metadata map[string]string) {
	merged := make(map[string]string, len(metadata)+1)
	for key, value := range metadata {
		merged[key] = value
	}
	merged["action"] = action

	message := describeAction(action, resourceID)

	switch action {
	case "org_preference_changed":
		message = describePreferenceAction(merged, resourceID)
	case "org_preference_enforcement_changed":
		message = describeEnforcementAction(merged, resourceID)
	case "org_policy_changed":
		message = describePolicyAction(merged, resourceID)
	}

	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		ActorEmail:   l.actorEmail(ctx, userID),
		Action:       ActionAdminAction,
		Message:      message,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		IPAddress:    ipAddress,
		Result:       ResultSuccess,
		Metadata:     merged,
	})
}

// actorEmail resolves the address of the person who made a change, so an audit row names
// them without every caller having to pass it. It is best-effort: an entry with a user id
// and no address is still useful, so a lookup failure must not drop the entry.
func (l *Logger) actorEmail(ctx context.Context, userID string) string {
	if l.actorLookup == nil || userID == "" {
		return ""
	}

	email, err := l.actorLookup.EmailForUser(ctx, userID)
	if err != nil {
		return ""
	}

	return email
}

// actionMessages phrases every audit action as a sentence a person can read.
//
// The action is a stable identifier for filtering; the message is what the log actually
// says. They are kept apart so a filter never has to parse prose and a message can improve
// without breaking a query. An action missing from this table still gets a readable
// fallback (see humaniseIdentifier), so a new writer is never blank.
var actionMessages = map[Action]string{
	ActionLoginSuccess:           "Signed in",
	ActionLoginFailed:            "Failed to sign in",
	ActionLogout:                 "Signed out",
	ActionRegister:               "Created an account",
	ActionPasswordChange:         "Changed their password",
	ActionPasswordReset:          "Reset their password",
	ActionEmailVerify:            "Verified their email address",
	ActionMFAEnabled:             "Enabled two-factor authentication",
	ActionMFADisabled:            "Disabled two-factor authentication",
	ActionMFALogin:               "Signed in with two-factor authentication",
	ActionSessionRevoked:         "Revoked a session",
	ActionAccountLocked:          "Account locked after repeated failures",
	ActionAccountUnlocked:        "Account unlocked",
	ActionCSRFFailure:            "Request rejected: missing or invalid CSRF token",
	ActionSigningFailure:         "Request rejected: signature did not verify",
	ActionRateLimitExceeded:      "Rate limit exceeded",
	ActionAPIClientCreated:       "Created an API client",
	ActionAPIClientRevoked:       "Revoked an API client",
	ActionAPIClientSecretRotated: "Rotated an API client secret",
	ActionSigningKeyRotated:      "Rotated the signing key",
	ActionUpdatePushed:           "Pushed an update",
	ActionUpdateCancelled:        "Cancelled an update push",
	ActionUpdateSyncStarted:      "Started an update sync",
	ActionUpdateSyncFailed:       "An update sync failed",
	ActionSettingsChanged:        "Changed settings",
	ActionWebhookTest:            "Sent a test to a webhook",
	ActionWebhookSecretRotated:   "Rotated a webhook secret",
	ActionMFAVerifyAttempt:       "Attempted an MFA verification",
	ActionMFAVerifySuccess:       "Completed an MFA verification",
	ActionMFAVerifyFailed:        "Failed an MFA verification",
	ActionServiceAccountCreated:  "Created a service account",
	ActionServiceAccountUpdated:  "Updated a service account",
	ActionServiceAccountDeleted:  "Deleted a service account",
	ActionAPIKeyCreated:          "Created an API key",
	ActionAPIKeyUpdated:          "Updated an API key",
	ActionAPIKeyRevoked:          "Revoked an API key",
	ActionAPIKeyDeleted:          "Deleted an API key",
	ActionAPIKeyRotated:          "Rotated an API key",
	ActionAPIKeyFailed:           "An API key request failed",
	ActionCommandExecuted:        "Ran a command on a device",
	ActionPTYSessionOpened:       "Opened a terminal session",
	ActionPTYSessionClosed:       "Closed a terminal session",
	ActionDeploySucceeded:        "Deployed a config to a device",
	ActionDeployFailed:           "A deploy to a device failed",
	ActionDeployRolledBack:       "Rolled a device back to its previous config",
	ActionDeployApplied:          "A device confirmed it applied its config",
	ActionDeployCredentialNew:    "Minted a deploy credential",
	ActionDeployCredentialOff:    "Revoked a deploy credential",
	ActionDeploySecretSet:        "Set an app secret on a device",
	ActionDeploySecretUnset:      "Removed an app secret from a device",
}

// composeMessage builds the sentence for an entry that did not supply one.
//
// It appends the subject the writer already recorded — the resource id, or a device id in
// metadata — so "Deployed a config to a device" becomes "Deployed a config to a device
// dev-0001". The metadata carries the specifics (which version, which key); the message
// carries the one line a person reads first.
func composeMessage(entry *Entry) string {
	base, known := actionMessages[entry.Action]
	if !known {
		base = humaniseIdentifier(string(entry.Action))
	}

	subject := entry.ResourceID
	if subject == "" && entry.Metadata != nil {
		subject = entry.Metadata["device_id"]
	}
	if subject == "" {
		return base
	}

	// The action message is a full sentence already when it has no subject to add; the
	// subject reads as a trailing noun rather than a new clause.
	return base + ": " + subject
}

// actionPhrases names what an admin action did, as a sentence stem.
//
// A lookup table rather than string manipulation: "delete_user" -> "Deleted user" reads as
// English, while turning underscores into spaces gives "Delete user", which is a label and
// not a record of something that already happened. An action with no entry falls back to a
// readable form of the identifier, so a new action is never blank.
var actionPhrases = map[string]string{
	"delete_user":              "Deleted user",
	"disable_user":             "Disabled user",
	"enable_user":              "Enabled user",
	"revoke_user_session":      "Revoked a session for user",
	"revoke_all_user_sessions": "Revoked every session for user",
	"unlock_account":           "Unlocked the account of user",
	"websocket_connect":        "Device opened a connection:",
	"websocket_disconnect":     "Device closed its connection:",
	"websocket_telemetry":      "Device sent telemetry:",
	"org_policy_changed":       "Changed an organisation policy",

	// Member and invitation lifecycle. These read as a sentence naming the person, so
	// the organisation's activity log answers "who joined, who was suspended, and by
	// whom" without opening anything else.
	"member_invited":       "Invited",
	"member_joined":        "Added",
	"member_role_changed":  "Changed the role of",
	"member_suspended":     "Suspended",
	"member_reinstated":    "Reinstated",
	"member_removed":       "Removed",
	"member_invite_cancel": "Cancelled the invitation for",

	// Time-boxed permission grants. The resource id is the target's address, so the
	// entry reads "Granted temporary access to jane@acme.io".
	"permission_elevated":          "Granted temporary access to",
	"permission_elevation_revoked": "Revoked temporary access from",
}

// describeAction turns an admin action identifier into a sentence a person can read.
//
// The resource id is appended when there is one, so the message names *what* was acted on:
// "Deleted user jane@acme.io" rather than "Deleted user". When the action is unknown, the
// identifier is humanised so the row is still informative instead of blank.
func describeAction(action, resourceID string) string {
	if action == "" {
		return ""
	}

	phrase, known := actionPhrases[action]
	if !known {
		phrase = humaniseIdentifier(action)
	}

	if resourceID == "" {
		return phrase
	}

	return phrase + " " + resourceID
}

// describeKeyedChange names the setting that moved, so an entry says
// "Changed organisation preference density on org-1 to compact" rather than only
// that something changed. It serves the preference, policy and enforcement
// writers, which differ only in the noun they use.
//
// An empty old value means the key was unset before the change; an empty new
// value means it was cleared.
func describeKeyedChange(noun string, metadata map[string]string, resourceID string) string {
	key := metadata["key"]
	oldValue := metadata["old_value"]
	newValue := metadata["new_value"]

	subject := "the organisation"
	if resourceID != "" {
		subject = resourceID
	}

	if key == "" {
		return "Changed an organisation " + noun + " on " + subject
	}

	message := "Changed organisation " + noun + " " + key + " on " + subject

	if oldValue != "" {
		message += " from " + oldValue
	}

	switch {
	case newValue != "":
		message += " to " + newValue
	case oldValue != "":
		message += " to unset"
	}

	return message
}

// The keyed writers, one per noun.
func describePreferenceAction(metadata map[string]string, resourceID string) string {
	return describeKeyedChange("preference", metadata, resourceID)
}

func describePolicyAction(metadata map[string]string, resourceID string) string {
	return describeKeyedChange("policy", metadata, resourceID)
}

func describeEnforcementAction(metadata map[string]string, resourceID string) string {
	return describeKeyedChange("preference enforcement", metadata, resourceID)
}

// humaniseIdentifier renders an unknown identifier as a sentence:
// "rotate_signing_key" -> "Rotate signing key".
//
// Only the first word is capitalised. Capitalising every word gives "Rotate Signing Key",
// which reads as a title rather than the record of something that happened.
func humaniseIdentifier(identifier string) string {
	words := strings.Split(identifier, "_")
	for i, word := range words {
		if word == "" {
			continue
		}
		if i == 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
			continue
		}
		words[i] = strings.ToLower(word)
	}

	return strings.Join(words, " ")
}

// UpdatePushed logs an update push event.
func (l *Logger) UpdatePushed(ctx context.Context, userID, pushID, version string, deviceCount int, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionUpdatePushed,
		ResourceType: "update_push",
		ResourceID:   pushID,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		Result:       ResultSuccess,
		Metadata: map[string]string{
			"version":      version,
			"device_count": fmt.Sprintf("%d", deviceCount),
		},
	})
}

// UpdateCancelled logs an update cancellation event.
func (l *Logger) UpdateCancelled(ctx context.Context, userID, pushID, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionUpdateCancelled,
		ResourceType: "update_push",
		ResourceID:   pushID,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		Result:       ResultSuccess,
	})
}

// UpdateSyncStarted logs an update sync start event.
func (l *Logger) UpdateSyncStarted(ctx context.Context, userID, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionUpdateSyncStarted,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultSuccess,
	})
}

// UpdateSyncFailed logs an update sync failure event.
func (l *Logger) UpdateSyncFailed(ctx context.Context, userID, ipAddress, userAgent, reason string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionUpdateSyncFailed,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultFailure,
		Metadata:  map[string]string{"reason": reason},
	})
}

// SettingsChanged logs a settings change event.
func (l *Logger) SettingsChanged(ctx context.Context, userID, section, action, ipAddress, userAgent string, metadata map[string]string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionSettingsChanged,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultSuccess,
		Metadata: map[string]string{
			"section": section,
			"action":  action,
		},
	})
}

// WebhookTest logs a webhook test event.
func (l *Logger) WebhookTest(ctx context.Context, userID, url, ipAddress, userAgent string, success bool, responseTimeMs int64) {
	result := ResultSuccess
	if !success {
		result = ResultFailure
	}
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionWebhookTest,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    result,
		Metadata: map[string]string{
			"webhook_url":      url,
			"response_time_ms": fmt.Sprintf("%d", responseTimeMs),
		},
	})
}

// WebhookSecretRotated logs a webhook secret rotation event.
func (l *Logger) WebhookSecretRotated(ctx context.Context, userID, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionWebhookSecretRotated,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultSuccess,
	})
}

// MFAVerifyAttempt logs an MFA verification attempt.
// 2: Added for audit compliance.
func (l *Logger) MFAVerifyAttempt(ctx context.Context, userID, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionMFAVerifyAttempt,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultPending,
	})
}

// MFAVerifySuccess logs a successful MFA verification.
// 2: Added for audit compliance.
func (l *Logger) MFAVerifySuccess(ctx context.Context, userID, sessionID, ipAddress string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionMFAVerifySuccess,
		IPAddress: ipAddress,
		Result:    ResultSuccess,
		Metadata:  map[string]string{"session_id": sessionID},
	})
}

// MFAVerifyFailed logs a failed MFA verification attempt.
// 2: Added for audit compliance.
func (l *Logger) MFAVerifyFailed(ctx context.Context, userID, ipAddress string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionMFAVerifyFailed,
		IPAddress: ipAddress,
		Result:    ResultFailure,
	})
}

// APIKeyCreated logs an API key creation event.
func (l *Logger) APIKeyCreated(ctx context.Context, userID, keyID, keyName, keyPrefix, scope, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIKeyCreated,
		ResourceType: "api_key",
		ResourceID:   keyID,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		Result:       ResultSuccess,
		Metadata: map[string]string{
			"key_name":   keyName,
			"key_prefix": keyPrefix,
			"scope":      scope,
		},
	})
}

// APIKeyUpdated logs an API key update event.
func (l *Logger) APIKeyUpdated(ctx context.Context, userID, keyID, keyName, changes, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIKeyUpdated,
		ResourceType: "api_key",
		ResourceID:   keyID,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		Result:       ResultSuccess,
		Metadata: map[string]string{
			"key_name": keyName,
			"changes":  changes,
		},
	})
}

// APIKeyRevoked logs an API key revocation event.
func (l *Logger) APIKeyRevoked(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIKeyRevoked,
		ResourceType: "api_key",
		ResourceID:   keyID,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		Result:       ResultSuccess,
		Metadata: map[string]string{
			"key_name": keyName,
		},
	})
}

// APIKeyDeleted logs an API key deletion event.
func (l *Logger) APIKeyDeleted(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIKeyDeleted,
		ResourceType: "api_key",
		ResourceID:   keyID,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		Result:       ResultSuccess,
		Metadata: map[string]string{
			"key_name": keyName,
		},
	})
}

// APIKeyRotated logs an API key rotation event.
func (l *Logger) APIKeyRotated(ctx context.Context, userID, keyID, keyName, ipAddress, userAgent string) {
	l.LogEvent(ctx, &Entry{
		UserID:       userID,
		Action:       ActionAPIKeyRotated,
		ResourceType: "api_key",
		ResourceID:   keyID,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		Result:       ResultSuccess,
		Metadata: map[string]string{
			"key_name": keyName,
		},
	})
}

// APIKeyFailed logs a failed API key authentication attempt.
func (l *Logger) APIKeyFailed(ctx context.Context, userID, keyPrefix, ipAddress, userAgent, reason string) {
	l.LogEvent(ctx, &Entry{
		UserID:    userID,
		Action:    ActionAPIKeyFailed,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Result:    ResultFailure,
		Metadata: map[string]string{
			"key_prefix": keyPrefix,
			"reason":     reason,
		},
	})
}

// CommandExecuted logs a device command execution attempt together with its.
// risk classification and the trace id of the originating request. Used by the.
// command execution path to leave an auditable trail for every command —.
// allowed, confirmation-gated, or blocked — so risky operations are traceable.
func (l *Logger) CommandExecuted(ctx context.Context, e CommandExecutedEvent) {
	metadata := map[string]string{
		"command":     e.Command,
		"device_id":   e.DeviceID,
		"dispatch_id": e.DispatchID,
	}
	if e.Reason != "" {
		metadata["reason"] = e.Reason
	}

	l.LogEvent(ctx, &Entry{
		UserID:       e.UserID,
		Action:       ActionCommandExecuted,
		ResourceType: "device",
		ResourceID:   e.DeviceID,
		IPAddress:    e.IPAddress,
		UserAgent:    e.UserAgent,
		Result:       e.Result,
		TraceID:      e.TraceID,
		RiskTier:     e.RiskTier,
		ActorType:    e.ActorType,
		ActorEmail:   e.ActorEmail,
		OldValue:     e.OldValue,
		NewValue:     e.NewValue,
		Metadata:     metadata,
	})
}

// CommandExecutedEvent carries the fields needed to audit a command execution.
// It is a value type so handlers assemble it without allocations when there is.
// nothing to record.
type CommandExecutedEvent struct {
	UserID     string
	DeviceID   string
	Command    string
	DispatchID string
	IPAddress  string
	UserAgent  string
	TraceID    string
	RiskTier   string
	Result     Result
	Reason     string
	ActorType  string
	ActorEmail string
	OldValue   string
	NewValue   string
}

// PTYSession logs a terminal session lifecycle event: opened, closed, or denied.
// Opening a shell is the most privileged operation the platform exposes, so it is
// audited separately from command execution and records who opened it, on which
// device, and why it ended.
func (l *Logger) PTYSession(ctx context.Context, e PTYSessionEvent) {
	metadata := map[string]string{
		"session_id": e.SessionID,
		"device_id":  e.DeviceID,
	}
	if e.Reason != "" {
		metadata["reason"] = e.Reason
	}
	if e.Recording {
		metadata["recording"] = "true"
	}

	action := ActionPTYSessionOpened
	if !e.Opened {
		action = ActionPTYSessionClosed
	}

	l.LogEvent(ctx, &Entry{
		UserID:       e.UserID,
		Action:       action,
		ResourceType: "device",
		ResourceID:   e.DeviceID,
		IPAddress:    e.IPAddress,
		UserAgent:    e.UserAgent,
		Result:       e.Result,
		// A terminal is always treated as critical-tier for audit purposes: it is
		// unbounded code execution, whether or not the caller reached it through
		// the confirmation flow.
		RiskTier: "critical",
		Metadata: metadata,
	})
}

// DeployEvent carries the fields needed to audit a deploy action.
//
// It deliberately has no field for a secret's value. A deploy audit row records that an
// app secret was set, for which app and key, and never what the value was: the audit
// trail is read far more widely than the secret store, and a value written here would be
// a copy of the secret in a table with no envelope and no per-device key.
type DeployEvent struct {
	UserID     string
	OrgID      string
	DeviceID   string
	Action     Action
	IPAddress  string
	UserAgent  string
	TraceID    string
	Result     Result
	ActorType  string
	ActorEmail string
	// Detail is a short human-readable note: the app and key of a secret, the reason a
	// deploy failed, the credential's name. It must never carry a secret value.
	Detail  string
	Version int
}

// Deploy logs a deploy action: the deploy itself, a rollback, a device reporting an
// applied version, or a credential/secret change.
//
// A deploy decides what code a device runs, so it is audited with the same weight as a
// command: who asked, for which device and organisation, at which version, and whether
// it succeeded. The detail is redacted on the way out, because a deploy failure can
// embed a signing or manifest error that quotes document content.
func (l *Logger) Deploy(ctx context.Context, e DeployEvent) {
	metadata := map[string]string{
		"device_id": e.DeviceID,
		"org_id":    e.OrgID,
	}
	if e.Version > 0 {
		metadata["version"] = strconv.Itoa(e.Version)
	}
	if e.Detail != "" {
		metadata["detail"] = redaction.DefaultRedactor.Redact(e.Detail)
	}

	l.LogEvent(ctx, &Entry{
		UserID:       e.UserID,
		OrgID:        e.OrgID,
		Action:       e.Action,
		ResourceType: "device",
		ResourceID:   e.DeviceID,
		IPAddress:    e.IPAddress,
		UserAgent:    e.UserAgent,
		Result:       e.Result,
		TraceID:      e.TraceID,
		// A deploy writes the config a device executes, which is fleet-affecting
		// authority, so it is classified with the risky operations rather than as an
		// ordinary settings change.
		RiskTier:   "high",
		ActorType:  e.ActorType,
		ActorEmail: e.ActorEmail,
		Metadata:   metadata,
	})
}

// PTYSessionEvent carries the fields needed to audit a terminal session. It is a
// value type so handlers assemble it without allocating when there is nothing to
// record.
type PTYSessionEvent struct {
	SessionID string
	DeviceID  string
	UserID    string
	Reason    string
	IPAddress string
	UserAgent string
	Result    Result
	// Opened distinguishes an open from a close for the same struct.
	Opened bool
	// Recording reports whether the session is being recorded.
	Recording bool
}
