package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// These tests prove the pause gate is a real refusal over a real request, not a
// display flag. The gap they close: is_active was stored and reported, but nothing
// consulted it, so "paused" organisations kept working.

type fakeChecker struct {
	lifecycle string
	err       error
	member    *organization.OrganizationMember
}

func (f *fakeChecker) GetMembership(_ context.Context, _, _ string) (interface{}, error) {
	if f.member == nil {
		return nil, errors.New("not a member")
	}

	return f.member, nil
}

func (f *fakeChecker) OrganizationLifecycle(_ context.Context, _ string) (string, error) {
	return f.lifecycle, f.err
}

// checkerWithoutLifecycle answers membership but cannot report lifecycle, which is
// what an un-wired deployment looks like. The gate must not break it.
type checkerWithoutLifecycle struct{}

func (checkerWithoutLifecycle) GetMembership(_ context.Context, _, _ string) (interface{}, error) {
	return &organization.OrganizationMember{Lifecycle: organization.MemberLifecycleActive}, nil
}

func pauseRequest(checker middleware.OrganizationMembershipChecker, method, path string) int {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	engine := gin.New()

	engine.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, &user.User{ID: "u1"})
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
	})

	engine.Use(middleware.NewOrganizationMembership(checker).Middleware())
	engine.Handle(method, path, func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	engine.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))

	return recorder.Code
}

func activeMember() *organization.OrganizationMember {
	return &organization.OrganizationMember{Lifecycle: organization.MemberLifecycleActive}
}

func TestPausedOrganizationRefusesOrdinaryRoutes(t *testing.T) {
	refused := []struct{ method, path string }{
		{http.MethodGet, "/v1/devices"},
		{http.MethodPost, "/v1/devices/imei-1/command"},
		{http.MethodGet, "/v1/organizations/:id/members"},
		{http.MethodGet, "/v1/organizations/:id/policy"},
		{http.MethodPatch, "/v1/organizations/:id/settings"},
		{http.MethodPost, "/v1/provisioning/repositories"},
	}

	for _, route := range refused {
		if status := pausedRequest(route.method, route.path); status != http.StatusForbidden {
			t.Fatalf("%s %s: expected 403 while paused, got %d", route.method, route.path, status)
		}
	}
}

// pausedRequest runs one request through the pause gate against a paused organisation
// with an active member, and returns the status the gate produced.
func pausedRequest(method, path string) int {
	checker := &fakeChecker{
		lifecycle: string(organization.OrganizationLifecycleInactive),
		member:    activeMember(),
	}

	return pauseRequest(checker, method, path)
}

func TestPausedOrganizationKeepsTheLifecycleRoutesOpen(t *testing.T) {
	// These are the routes that must work while paused, or an admin could never undo
	// the pause: reading the org so the console can offer Resume, resuming, and
	// deleting an organisation that is already paused.
	allowed := []struct{ method, path string }{
		{http.MethodGet, "/v1/organizations/:id"},
		{http.MethodDelete, "/v1/organizations/:id"},
		{http.MethodPost, "/v1/organizations/:id/pause"},
		{http.MethodPost, "/v1/organizations/:id/resume"},
	}

	for _, route := range allowed {
		if status := pausedRequest(route.method, route.path); status == http.StatusForbidden {
			t.Fatalf("%s %s: expected the lifecycle route to stay open while paused, got 403", route.method, route.path)
		}
	}
}

func TestActiveOrganizationIsNeverRefusedByThePauseGate(t *testing.T) {
	checker := &fakeChecker{
		lifecycle: string(organization.OrganizationLifecycleActive),
		member:    activeMember(),
	}

	if status := pauseRequest(checker, http.MethodGet, "/v1/devices"); status != http.StatusOK {
		t.Fatalf("active organisation: expected 200, got %d", status)
	}
}

func TestArchivedOrganizationIsRefused(t *testing.T) {
	checker := &fakeChecker{
		lifecycle: string(organization.OrganizationLifecycleArchived),
		member:    activeMember(),
	}

	// Archived is refused even on the routes pausing leaves open: a deleted
	// organisation has nothing to resume.
	if status := pauseRequest(checker, http.MethodGet, "/v1/organizations/:id"); status != http.StatusForbidden {
		t.Fatalf("archived organisation: expected 403, got %d", status)
	}
}

func TestPauseGateFailsClosedOnAReadError(t *testing.T) {
	checker := &fakeChecker{
		err:    errors.New("database exploded"),
		member: activeMember(),
	}

	if status := pauseRequest(checker, http.MethodGet, "/v1/devices"); status != http.StatusForbidden {
		t.Fatalf("an unreadable lifecycle must refuse, got %d", status)
	}
}

func TestPauseGateDoesNotBreakACheckerWithoutLifecycleSupport(t *testing.T) {
	// A checker that cannot answer is a capability gap, not evidence of a pause.
	// Refusing here would take every un-wired deployment offline.
	if status := pauseRequest(checkerWithoutLifecycle{}, http.MethodGet, "/v1/devices"); status != http.StatusOK {
		t.Fatalf("checker without lifecycle support: expected 200, got %d", status)
	}
}
