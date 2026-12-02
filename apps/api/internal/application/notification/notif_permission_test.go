package notification

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

type gateUserRepo struct {
	user.Repository
	settings *user.NotificationSettings
}

func (r *gateUserRepo) FindByID(context.Context, string) (*user.User, error) {
	return &user.User{ID: "u1", Email: "u1@example.test", Name: "User One"}, nil
}

func (r *gateUserRepo) GetNotifications(context.Context, string) (*user.NotificationSettings, error) {
	return r.settings, nil
}

type gateAuthorizer struct {
	allowed bool
	err     error
	calls   int
	orgID   string
	userID  string
}

func (a *gateAuthorizer) CanReceiveDeviceNotification(_ context.Context, orgID, userID string) (bool, error) {
	a.calls++
	a.orgID = orgID
	a.userID = userID
	return a.allowed, a.err
}

func newGateService(auth DeviceNotificationAuthorizer) *Service {
	settings := user.DefaultNotificationSettings()
	settings.Email.DeviceOffline = true

	return &Service{
		userRepo:         &gateUserRepo{settings: settings},
		deviceNotifyAuth: auth,
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestDeviceNotificationGateBlocksWithoutPermission(t *testing.T) {
	auth := &gateAuthorizer{allowed: false}
	svc := newGateService(auth)

	err := svc.SendNotification(context.Background(), EventData{
		EventType:      EventTypeDeviceOffline,
		UserID:         "u1",
		OrganizationID: "org-1",
	})

	if err != nil {
		t.Fatalf("SendNotification returned %v", err)
	}
	if auth.calls != 1 {
		t.Fatalf("authorizer calls = %d, want 1", auth.calls)
	}
	if auth.orgID != "org-1" || auth.userID != "u1" {
		t.Fatalf("authorizer called with org=%q user=%q", auth.orgID, auth.userID)
	}
}

func TestDeviceNotificationGateFailsClosedOnReadError(t *testing.T) {
	auth := &gateAuthorizer{err: errors.New("database unavailable")}
	svc := newGateService(auth)

	if err := svc.SendNotification(context.Background(), EventData{
		EventType:      EventTypeDeviceOffline,
		UserID:         "u1",
		OrganizationID: "org-1",
	}); err != nil {
		t.Fatalf("SendNotification returned %v", err)
	}
	if auth.calls != 1 {
		t.Fatalf("authorizer calls = %d, want 1", auth.calls)
	}
}

func TestDeviceNotificationGateIgnoresNonDeviceEvents(t *testing.T) {
	auth := &gateAuthorizer{allowed: false}
	svc := newGateService(auth)

	if err := svc.SendNotification(context.Background(), EventData{
		EventType:      EventTypeThresholdBreach,
		UserID:         "u1",
		OrganizationID: "org-1",
	}); err != nil {
		t.Fatalf("SendNotification returned %v", err)
	}
	if auth.calls != 0 {
		t.Fatalf("authorizer calls = %d, want 0 for a threshold event", auth.calls)
	}
}

func TestDeviceNotificationGateIgnoresEventsWithoutOrganisation(t *testing.T) {
	auth := &gateAuthorizer{allowed: false}
	svc := newGateService(auth)

	if err := svc.SendNotification(context.Background(), EventData{
		EventType: EventTypeDeviceOffline,
		UserID:    "u1",
	}); err != nil {
		t.Fatalf("SendNotification returned %v", err)
	}
	if auth.calls != 0 {
		t.Fatalf("authorizer calls = %d, want 0 without an organisation", auth.calls)
	}
}
