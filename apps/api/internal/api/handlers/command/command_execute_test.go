package command

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	cmdSvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/command"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	domaincommand "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	domainconfirmation "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/confirmation"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

// fakeAudit captures CommandExecuted events so tests can assert on what the.
// handler would persist to the audit trail.
type fakeAudit struct {
	events []audit.CommandExecutedEvent
}

func (f *fakeAudit) CommandExecuted(_ context.Context, e audit.CommandExecutedEvent) {
	f.events = append(f.events, e)
}

// fakeConfirmation is a configurable ConfirmationConsumer for tests. By.
// default ConsumeForCommand succeeds; tests flip consumeErr to simulate.
// invalid/expired/consumed/mismatched tokens.
type fakeConfirmation struct {
	consumeErr error
	calls      int
}

func (f *fakeConfirmation) ConsumeForCommand(_ context.Context, _, _, _, _ string) error {
	f.calls++
	return f.consumeErr
}

// newHandlerWithFakes builds an ExecuteHandler wired with a fake audit logger
// and a shared Authorizer backed by the fake confirmation consumer.
func newHandlerWithFakes(t *testing.T, confirm cmdSvc.ConfirmationConsumer) (*ExecuteHandler, *fakeAudit) {
	t.Helper()
	f := &fakeAudit{}
	h := &ExecuteHandler{
		authorizer: cmdSvc.NewAuthorizer(confirm, true),
		audit:      f,
	}
	return h, f
}

func newContextWithActor(user *user.User) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/device/imei/command", nil)
	c.Set(middleware.ContextKeyOrganizationID, "org-1")
	if user != nil {
		c.Set(middleware.ContextKeyUser, user)
	}
	return c, w
}

// withMFASession sets an MFA-verified session in the gin context, mirroring.
// the cookie-auth middleware, so the handler can derive MFAVerified=true.
func withMFASession(c *gin.Context) {
	now := time.Now()
	c.Set(middleware.ContextKeySession, &session.Session{ID: "sess-1", MFAVerifiedAt: &now})
}

func TestAuthorizeCommand_AllowsLowRisk(t *testing.T) {
	h, aud := newHandlerWithFakes(t, nil)
	c, _ := newContextWithActor(&user.User{ID: "user-1"})

	if !h.authorizeCommand(c, commandRequest{Command: domaincommand.TypeCheckUpdate}, "imei-1") {
		t.Fatal("expected low-risk command to be authorized")
	}
	if len(aud.events) != 0 {
		t.Errorf("expected no audit event on allow, got %d", len(aud.events))
	}
}

func TestAuthorizeCommand_BlocksExpiredConfirmationToken(t *testing.T) {
	confirm := &fakeConfirmation{consumeErr: domainconfirmation.ErrExpired}
	h, aud := newHandlerWithFakes(t, confirm)
	c, w := newContextWithActor(&user.User{ID: "user-1"})

	if h.authorizeCommand(c, commandRequest{Command: "PTY_SESSION_OPEN", ConfirmationToken: "tok-expired"}, "imei-1") {
		t.Fatal("expected expired token to be rejected")
	}
	if w.Code != http.StatusTooEarly {
		t.Errorf("status = %d, want %d", w.Code, http.StatusTooEarly)
	}
	if len(aud.events) != 1 || aud.events[0].Reason != "confirmation required" {
		t.Fatalf("expected blocked audit with reason 'confirmation required', got %v", aud.events)
	}
}

func TestAuthorizeCommand_BlocksMismatchedConfirmationToken(t *testing.T) {
	confirm := &fakeConfirmation{consumeErr: domainconfirmation.ErrMismatch}
	h, _ := newHandlerWithFakes(t, confirm)
	c, w := newContextWithActor(&user.User{ID: "user-1"})

	if h.authorizeCommand(c, commandRequest{Command: "PTY_SESSION_OPEN", ConfirmationToken: "tok-other"}, "imei-1") {
		t.Fatal("expected mismatched token to be rejected")
	}
	if w.Code != http.StatusTooEarly {
		t.Errorf("status = %d, want %d", w.Code, http.StatusTooEarly)
	}
}

func TestAuthorizeCommand_BlocksCriticalWithoutMFAEvenWithToken(t *testing.T) {
	// Critical-tier requires MFA; a token alone is insufficient without an.
	// MFA-verified session.
	confirm := &fakeConfirmation{}
	h, aud := newHandlerWithFakes(t, confirm)
	c, w := newContextWithActor(&user.User{ID: "user-1"})

	if h.authorizeCommand(c, commandRequest{Command: "PTY_SESSION_OPEN", ConfirmationToken: "tok-1"}, "imei-1") {
		t.Fatal("expected critical command without MFA to be blocked")
	}
	if w.Code != http.StatusTooEarly {
		t.Errorf("status = %d, want %d", w.Code, http.StatusTooEarly)
	}
	if len(aud.events) != 1 || aud.events[0].RiskTier != "critical" {
		t.Fatalf("expected 1 blocked critical audit event, got %v", aud.events)
	}
}

func TestAuthorizeCommand_AllowsCriticalWithMFAAndValidToken(t *testing.T) {
	// With an MFA-verified session AND a valid confirmation token, the.
	// evaluator returns Allow for a critical command and the handler proceeds.
	confirm := &fakeConfirmation{}
	h, aud := newHandlerWithFakes(t, confirm)
	c, _ := newContextWithActor(&user.User{ID: "user-1"})
	withMFASession(c)

	if !h.authorizeCommand(c, commandRequest{Command: "PTY_SESSION_OPEN", ConfirmationToken: "tok-1"}, "imei-1") {
		t.Fatal("expected critical command with MFA + valid token to be authorized")
	}
	if confirm.calls != 1 {
		t.Errorf("expected confirmation consumer to be called once, got %d", confirm.calls)
	}
	if len(aud.events) != 0 {
		t.Errorf("expected no audit event on allowed critical, got %d", len(aud.events))
	}
}

func TestAuthorizeCommand_BlocksCriticalWithMFAButNoToken(t *testing.T) {
	confirm := &fakeConfirmation{}
	h, aud := newHandlerWithFakes(t, confirm)
	c, w := newContextWithActor(&user.User{ID: "user-1"})
	withMFASession(c)

	if h.authorizeCommand(c, commandRequest{Command: "PTY_SESSION_OPEN"}, "imei-1") {
		t.Fatal("expected critical command with MFA but no token to be blocked")
	}
	if w.Code != http.StatusTooEarly {
		t.Errorf("status = %d, want %d", w.Code, http.StatusTooEarly)
	}
	if len(aud.events) != 1 || aud.events[0].Reason != "confirmation required" {
		t.Fatalf("expected blocked audit for missing token, got %v", aud.events)
	}
}

// A generic consume error (not a known sentinel) still results in a 425 block.
func TestAuthorizeCommand_BlocksOnUnknownConsumeError(t *testing.T) {
	confirm := &fakeConfirmation{consumeErr: errors.New("db unavailable")}
	h, _ := newHandlerWithFakes(t, confirm)
	c, w := newContextWithActor(&user.User{ID: "user-1"})

	if h.authorizeCommand(c, commandRequest{Command: "PTY_SESSION_OPEN", ConfirmationToken: "tok-1"}, "imei-1") {
		t.Fatal("expected unknown consume error to block")
	}
	if w.Code != http.StatusTooEarly {
		t.Errorf("status = %d, want %d", w.Code, http.StatusTooEarly)
	}
}

func TestValidateCommandRequest_ReturnsFieldDetails(t *testing.T) {
	h, _ := newHandlerWithFakes(t, nil)
	verr := h.validateCommandRequest("", "", "")
	if verr == nil {
		t.Fatal("expected a validation error for empty imei/command")
	}
	details, ok := domainerrors.ValidationDetailsOf(verr)
	if !ok {
		t.Fatalf("expected a ValidationError, got %T: %v", verr, verr)
	}
	// Empty imei + empty command must each produce a field detail.
	fields := map[string]bool{}
	for _, d := range details {
		fields[d.Field] = true
	}
	if !fields["deviceId"] {
		t.Errorf("expected a deviceId detail, got %+v", details)
	}
	if !fields["command"] {
		t.Errorf("expected a command detail, got %+v", details)
	}
}

func TestValidateCommandRequest_NilWhenValid(t *testing.T) {
	h, _ := newHandlerWithFakes(t, nil)
	if verr := h.validateCommandRequest("imei-1", domaincommand.TypeCheckUpdate, ""); verr != nil {
		t.Fatalf("expected nil for valid input, got %v", verr)
	}
}
